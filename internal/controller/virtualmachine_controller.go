/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"

	computev1 "github.com/luis50019/DHCP/api/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// VirtualMachineReconciler reconciles a VirtualMachine object
type VirtualMachineReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=compute.sim.io,resources=virtualmachines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=compute.sim.io,resources=virtualmachines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=compute.sim.io,resources=virtualmachines/finalizers,verbs=update

// +kubebuilder:rbac:groups=compute.sim.io,resources=ipaddresses,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=compute.sim.io,resources=ipaddresses/status,verbs=get;update;patch

// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the VirtualMachine object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.24.1/pkg/reconcile
// SetupWithManager sets up the controller with the Manager.
func (r *VirtualMachineReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {
	// Obtener el logger del contexto.
	logger := logf.FromContext(ctx)

	// Crear una instancia vacía donde Kubernetes cargará
	// la VirtualMachine solicitada.
	vm := &computev1.VirtualMachine{}

	// Buscar la VirtualMachine usando el nombre y namespace
	// que vienen en la solicitud de reconciliación.
	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name:      req.Name,
			Namespace: req.Namespace,
		},
		vm,
	); err != nil {
		// Si la VirtualMachine ya fue eliminada,
		// no se considera un error.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Nombre del Finalizer que utilizará este controlador.
	const virtualMachineFinalizer = "compute.sim.io/finalizer"

	// Verificar si la VirtualMachine está siendo eliminada.
	if vm.DeletionTimestamp.IsZero() {
		// Validamos si ya tiene un finalizer.
		if !controllerutil.ContainsFinalizer(
			vm,
			virtualMachineFinalizer,
		) {
			logger.Info(
				"Agregando Finalizer a la VirtualMachine",
				"name",
				vm.Name,
				"namespace",
				vm.Namespace,
			)

			controllerutil.AddFinalizer(
				vm,
				virtualMachineFinalizer,
			)

			if err := r.Update(ctx, vm); err != nil {
				return ctrl.Result{}, err
			}

			// Volver a ejecutar Reconcile para continuar
			// con la VM que ya contiene el Finalizer.
			return ctrl.Result{
				Requeue: true,
			}, nil
		}

		// llamando a la funcion reconcileConfigMap

		if err := r.reconcileConfigMap(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcilePod(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileIPAddress(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.reconcileConfigMap(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

	} else {

		// llamando a la fucnion ReconcileConfigMap

		logger.Info(
			"VirtualMachine en proceso de eliminación",
			"name",
			vm.Name,
			"namespace",
			vm.Namespace,
		)

		if err := r.releaseIPAddress(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

		if err := r.cleanupResources(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

		controllerutil.RemoveFinalizer(
			vm,
			virtualMachineFinalizer,
		)

		if err := r.Update(ctx, vm); err != nil {
			return ctrl.Result{}, err
		}

		logger.Info(
			"Ip liberada",
			"name",
			vm.Name,
			"namespace",
			vm.Namespace,
		)

		return ctrl.Result{}, nil

	}

	return ctrl.Result{}, nil
}

// releaseIPAddress busca la IP asignada a la VirtualMachine
// y cambia su estado de "allocated" a "free".
func (r *VirtualMachineReconciler) releaseIPAddress(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	logger := logf.FromContext(ctx)

	// Si la VM no tiene una IP asignada,
	// no hay ninguna dirección que liberar.
	if vm.Status.AssignedIP == "" {
		logger.Info(
			"La VirtualMachine no tiene una IP asignada",
			"name",
			vm.Name,
			"namespace",
			vm.Namespace,
		)

		return nil
	}

	// Obtener el recurso IPAddress.
	ipAddress := &computev1.IPAddress{}

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name:      "ip-01",
			Namespace: vm.Namespace,
		},
		ipAddress,
	); err != nil {
		return err
	}

	// Buscar la IP que está asignada a la VM.
	for i := range ipAddress.Spec.Addresses {
		ip := &ipAddress.Spec.Addresses[i]

		// Comparar la IP almacenada en el status
		// con las IP disponibles.
		if ip.IP == vm.Status.AssignedIP {
			// Liberar la dirección.
			ip.Status = "free"

			// Indicar que ya no pertenece
			// a ninguna VirtualMachine.
			ip.AssignedTo = "none"

			// Guardar los cambios en Kubernetes.
			if err := r.Update(
				ctx,
				ipAddress,
			); err != nil {
				return err
			}

			logger.Info(
				"IP liberada correctamente",
				"ip",
				ip.IP,
				"virtualMachine",
				vm.Name,
			)

			return nil
		}
	}

	logger.Info(
		"No se encontró la IP asignada",
		"ip",
		vm.Status.AssignedIP,
		"virtualMachine",
		vm.Name,
	)

	return nil
}

func (r *VirtualMachineReconciler) reconcileIPAddress(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	logger := logf.FromContext(ctx)

	// Obtener el recurso IPAddress.
	ipAddress := &computev1.IPAddress{}

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name:      "ip-01",
			Namespace: vm.Namespace,
		},
		ipAddress,
	); err != nil {
		return err
	}

	// Si la VM ya tiene una IP, verificar que la IP
	// esté marcada correctamente como allocated.
	if vm.Status.AssignedIP != "" {
		for i := range ipAddress.Spec.Addresses {
			ip := &ipAddress.Spec.Addresses[i]

			if ip.IP == vm.Status.AssignedIP {
				// Si ya está asignada correctamente,
				// no hay nada más que hacer.
				if ip.Status == "allocated" &&
					ip.AssignedTo == vm.Name {
					return nil
				}

				// Corregir el estado de la IP.
				ip.Status = "allocated"
				ip.AssignedTo = vm.Name

				if err := r.Update(
					ctx,
					ipAddress,
				); err != nil {
					return err
				}

				logger.Info(
					"Estado de IP sincronizado",
					"ip",
					ip.IP,
					"virtualMachine",
					vm.Name,
				)

				return nil
			}
		}

		// La VM tiene una IP, pero no existe
		// dentro del recurso IPAddress.
		logger.Info(
			"La IP de la VM no existe en IPAddress",
			"ip",
			vm.Status.AssignedIP,
			"virtualMachine",
			vm.Name,
		)

		return nil
	}

	// La VM todavía no tiene una IP.
	// Buscar la primera dirección libre.
	indexIPAddress := -1

	for i := range ipAddress.Spec.Addresses {
		if ipAddress.Spec.Addresses[i].Status == "free" {
			indexIPAddress = i
			break
		}
	}

	// No hay direcciones disponibles.
	if indexIPAddress == -1 {
		logger.Info(
			"No hay direcciones IP disponibles",
			"virtualMachine",
			vm.Name,
			"namespace",
			vm.Namespace,
		)

		return nil
	}

	// Obtener la IP seleccionada.
	assignedIP := ipAddress.Spec.Addresses[indexIPAddress].IP

	// Marcar la IP como ocupada.
	ipAddress.Spec.Addresses[indexIPAddress].Status = "allocated"
	ipAddress.Spec.Addresses[indexIPAddress].AssignedTo = vm.Name

	// Guardar el cambio en IPAddress.
	if err := r.Update(
		ctx,
		ipAddress,
	); err != nil {
		return err
	}

	// Guardar la IP en el status de la VM.
	vm.Status.AssignedIP = assignedIP
	vm.Status.Phase = "Bound"

	if err := r.Status().Update(
		ctx,
		vm,
	); err != nil {
		return err
	}

	logger.Info(
		"IP asignada correctamente",
		"ip",
		assignedIP,
		"virtualMachine",
		vm.Name,
	)

	return nil
}

// funcion reconcileConfigMap
func (r *VirtualMachineReconciler) reconcileConfigMap(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	// Obtener el logger del contexto.
	logger := logf.FromContext(ctx)

	// El ConfigMap tendrá el mismo nombre de la VM
	// seguido del sufijo "-dhcp".
	configMapName := vm.Name + "-dhcp"

	// Crear el objeto que representa el ConfigMap.
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      configMapName,
			Namespace: vm.Namespace,
		},
	}

	// Crear el ConfigMap si no existe o actualizarlo
	// si ya fue creado anteriormente.
	operationResult, err := controllerutil.CreateOrUpdate(
		ctx,
		r.Client,
		configMap,
		func() error {
			// Inicializar el mapa Data si todavía no existe.
			if configMap.Data == nil {
				configMap.Data = make(map[string]string)
			}

			// Si la VirtualMachine todavía no tiene una IP,
			// ip.txt quedará vacío.
			//
			// Cuando la IP sea asignada, esta misma función
			// actualizará ip.txt con la dirección obtenida.
			configMap.Data["ip.txt"] = vm.Status.AssignedIP

			// Registrar la VirtualMachine como propietaria
			// del ConfigMap.
			return controllerutil.SetControllerReference(
				vm,
				configMap,
				r.Scheme,
			)
		},
	)

	if err != nil {
		return err
	}

	logger.Info(
		"ConfigMap reconciliado correctamente",
		"name",
		configMapName,
		"namespace",
		vm.Namespace,
		"operation",
		string(operationResult),
		"assignedIP",
		vm.Status.AssignedIP,
	)

	return nil
}

func (r *VirtualMachineReconciler) reconcilePod(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	// Nombre del Pod.
	podName := vm.Name + "-dhcp"

	// Objeto donde se cargará el Pod si ya existe.
	existingPod := &corev1.Pod{}

	// Buscar el Pod en Kubernetes.
	err := r.Get(
		ctx,
		types.NamespacedName{
			Name:      podName,
			Namespace: vm.Namespace,
		},
		existingPod,
	)

	// Si el Pod ya existe, no intentamos actualizarlo.
	// El Pod obtiene los cambios de IP mediante el ConfigMap.
	if err == nil {
		return nil
	}

	// Si ocurrió un error diferente a "Pod no encontrado",
	// devolvemos el error.
	if client.IgnoreNotFound(err) != nil {
		return err
	}

	// Si llegamos aquí, significa que el Pod no existe.
	// Entonces construimos un Pod nuevo.
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: vm.Namespace,
		},

		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "dhcp-client",
					Image: "alpine:latest",

					Command: []string{"/bin/sh", "-c"},
					Args: []string{`
						echo "[DHCP Client] Inicializando interfaz de red..."
							while true; do
								if [ -s /etc/dhcp/ip.txt ]; then
									CURRENT_IP=$(cat /etc/dhcp/ip.txt)
									echo "[$(date -u +'%Y-%m-%dT%H:%M:%SZ')] [DHCP Client] Estado de red: Asignado (IP: $CURRENT_IP)"
								else
									echo "[$(date -u +'%Y-%m-%dT%H:%M:%SZ')] [DHCP Client] Estado de red: Solicitando asignacion DHCP..."
								fi
								sleep 5
							done`,
					},

					VolumeMounts: []corev1.VolumeMount{
						{
							Name:      "dhcp-config",
							MountPath: "/etc/dhcp",
							ReadOnly:  true,
						},
					},
				},
			},

			Volumes: []corev1.Volume{
				{
					Name: "dhcp-config",

					VolumeSource: corev1.VolumeSource{
						ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{
								Name: podName,
							},
						},
					},
				},
			},
		},
	}

	// Registrar la VirtualMachine como propietaria del Pod.
	if err := controllerutil.SetControllerReference(
		vm,
		pod,
		r.Scheme,
	); err != nil {
		return err
	}

	// Crear el Pod.
	return r.Create(ctx, pod)
}

func (r *VirtualMachineReconciler) cleanupResources(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vm.Name + "-dhcp",
			Namespace: vm.Namespace,
		},
	}

	if err := client.IgnoreNotFound(
		r.Delete(ctx, pod),
	); err != nil {
		return err
	}

	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vm.Name + "-dhcp",
			Namespace: vm.Namespace,
		},
	}

	if err := client.IgnoreNotFound(
		r.Delete(ctx, configMap),
	); err != nil {
		return err
	}

	return nil
}

func (r *VirtualMachineReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&computev1.VirtualMachine{}).
		Owns(&corev1.Pod{}).
		Owns(&corev1.ConfigMap{}).
		Named("virtualmachine").
		Complete(r)
}
