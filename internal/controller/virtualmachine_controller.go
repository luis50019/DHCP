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
	}

	return ctrl.Result{}, nil
}

func (r *VirtualMachineReconciler) reconcileIPAddress(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	if vm.Status.AssignedIP != "" {
		return nil
	}
	logger := logf.FromContext(ctx)

	// Obtener el recurso IPAddress que contiene
	// la lista de direcciones disponibles
	ipAddress := &computev1.IPAddress{}

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name:      "ip-01",
			Namespace: "default",
		},
		ipAddress,
	); err != nil {
		return err
	}

	// Buscar la primera IP cuyo estado sea "free".
	// TODO: modifcar para ahora usar el indice
	var indexIpAddress int = -1

	for i := range ipAddress.Spec.Addresses {
		ip := &ipAddress.Spec.Addresses[i]

		if ip.Status == "free" {
			indexIpAddress = i
			break
		}
	}

	// Si no existe una IP libre, no podemos asignar una.
	if indexIpAddress == -1 {
		logger.Info(
			"Sin ips disponible",
			"name",
			vm.Name,
			"namespace",
			vm.Namespace,
		)
		return nil
	}

	// Cambiar el estado de la IP.
	ipAddress.Spec.Addresses[indexIpAddress].Status = "allocated"

	// Registrar el nombre de la VirtualMachine
	// que utiliza la IP.
	ipAddress.Spec.Addresses[indexIpAddress].AssignedTo = vm.Name

	// Guardar el nuevo estado en Kubernetes.
	if err := r.Update(
		ctx,
		ipAddress,
	); err != nil {
		return err
	}

	// Guardar la dirección asignada en la VM.
	vm.Status.AssignedIP = ipAddress.Spec.Addresses[indexIpAddress].IP
	// Cambiar el estado de la VM a Bound.
	vm.Status.Phase = "Bound"

	// Actualizar el status de la VirtualMachine.
	if err := r.Status().Update(
		ctx,
		vm,
	); err != nil {
		return err
	}

	// Obtener el ConfigMap para escribir la IP.
	configMap := &corev1.ConfigMap{}

	configMapName := vm.Name + "-dhcp"

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name:      configMapName,
			Namespace: vm.Namespace,
		},
		configMap,
	); err != nil {
		return err
	}

	// Si Data no existe, crear el mapa.
	if configMap.Data == nil {
		configMap.Data = make(map[string]string)
	}

	// Escribir la dirección IP dentro de ip.txt.
	configMap.Data["ip.txt"] = ipAddress.Spec.Addresses[indexIpAddress].IP

	// Actualizar el ConfigMap.
	if err := r.Update(
		ctx,
		configMap,
	); err != nil {
		return err
	}

	return nil
}

// funciona configMap
func (r *VirtualMachineReconciler) reconcileConfigMap(
	ctx context.Context,
	vm *computev1.VirtualMachine,
) error {
	// El ConfigMap tendrá el mismo nombre de la VM pero le agregamos dhcp
	logger := logf.FromContext(ctx)
	configMapName := vm.Name + "-dhcp"
	logger.Info(
		"nombre: ",
		"name",
		configMapName,
		"namespace",
		vm.Namespace,
	)

	// Crear el objeto que representará el ConfigMap.
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      configMapName,
			Namespace: vm.Namespace,
		},
	}

	// CreateOrUpdate evita que el controlador falle
	// si el ConfigMap ya existe.
	_, err := controllerutil.CreateOrUpdate(
		ctx,
		r.Client,
		configMap,
		func() error {
			// Si el mapa Data todavía no existe, crearlo.
			if configMap.Data == nil {
				configMap.Data = make(map[string]string)
			}

			// Crear ip.txt vacío solamente si todavía
			configMap.Data["ip.txt"] = vm.Status.AssignedIP
			// Indicar que el ConfigMap pertenece
			// a esta VirtualMachine.
			return controllerutil.SetControllerReference(
				vm,
				configMap,
				r.Scheme,
			)
		},
	)

	return err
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
					Name:  "dhcp",
					Image: "busybox:1.37",

					Command: []string{
						"sh",
						"-c",
						"while true; do cat /etc/dhcp/ip.txt; sleep 10; done",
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

func (r *VirtualMachineReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&computev1.VirtualMachine{}).
		Named("virtualmachine").
		Complete(r)
}
