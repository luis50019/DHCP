# DHCP

## Evidencias de funcionamiento

Las evidencias de las pruebas del Operator se encuentran en:

[Ver pruebas y evidencias](docs/pruebas.md)

## Compilación y despliegue en un clúster local

Este proyecto fue desarrollado y probado utilizando **Kubernetes mediante k3s** en un entorno local. El Operator fue generado con Kubebuilder y está implementado en Go.

### Requisitos

Antes de ejecutar el proyecto se requiere tener instalado:

* Go.
* Docker.
* kubectl.
* k3s.
* Kubebuilder.

También es necesario que el clúster se encuentre activo y que `kubectl` tenga acceso a él.

```text
Ready
```

### 1. Clonar el repositorio

```bash
git clone git@github.com:luis50019/DHCP.git
cd DHCP
```

### 2. Descargar las dependencias de Go

```bash
go mod download
```

### 3. Formatear y compilar el proyecto

Ejecutar:

```bash
go fmt ./...
go build ./...
```

Si la compilación termina sin errores, el código del Operator está listo para ejecutarse.

### 4. Generar el código y los manifiestos

Ejecutar:

```bash
make generate
make manifests
```

El comando `make generate` genera el código auxiliar requerido por Kubebuilder.

El comando `make manifests` genera o actualiza: los manifiestos de los CRDs, las configuraciones RBAC, los esquemas OpenAPI v3.

### 5. Instalar los CRDs

Instalar las definiciones de los recursos:

```bash
make install
```

Comprobar que los CRDs fueron instalados:

```bash
kubectl get crds | grep sim.io
```

Deben aparecer recursos similares a:

```text
ipaddresses.compute.sim.io
virtualmachines.compute.sim.io
```

### 6. Ejecutar el controlador

En una terminal, desde la raíz del proyecto, ejecutar:

```bash
make run
```

El controlador permanecerá ejecutándose y observará los recursos de tipo `VirtualMachine`.

Esta terminal debe mantenerse abierta durante las pruebas.

### 7. Crear el grupo inicial de direcciones IP

En una segunda terminal, ejecutar:

```bash
kubectl apply \
-f config/samples/compute_v1_ipaddress.yaml
```

Comprobar el estado inicial del IP Pool:

```bash 
kubectl get ipaddresses.compute.sim.io ip-01 -n default -o yaml
```

Debe aparecer algo parecido a:
```bash

apiVersion: compute.sim.io/v1
kind: IPAddress
metadata:
  name: ip-01
  namespace: default
spec:
  addresses:
    - ip: 192.168.100.6
      status: free
      assignedTo: none

    - ip: 192.168.100.7
      status: free
      assignedTo: none
```

### 8. Crear una VirtualMachine

Ejecutar:

```bash
kubectl apply \
-f config/samples/compute_v1_virtualmachine.yaml
```

El Operator detectará el recurso y realizará las siguientes acciones:

1. Agregará un Finalizer a la `VirtualMachine`.
2. Buscará una dirección IP disponible.
3. Cambiará el estado de la IP de `free` a `allocated`.
4. Actualizará el estado de la `VirtualMachine` a `Bound`.
5. Creará un ConfigMap con la dirección IP.
6. Creará un Pod que montará el ConfigMap en `/etc/dhcp`.

### 9. Verificar el estado de la VirtualMachine

Ejecutar:

```bash
kubectl get virtualmachine vm-test -o yaml
```

El resultado debe incluir:

```yaml
status:
  assignedIP: 192.168.100.6
  phase: Bound
```

### 10. Verificar el Pod

Ejecutar:

```bash
kubectl get pods
```

El Pod debe aparecer en ejecución:

```text
NAME           READY   STATUS    RESTARTS   AGE
vm-test-dhcp   1/1     Running   0          10s
```

El valor de `RESTARTS` debe permanecer en `0`.

### 11. Consultar los logs del cliente DHCP

Ejecutar:

```bash
kubectl logs -f pod/vm-test-dhcp
```

El contenedor mostrará periódicamente el estado de la dirección IP obtenida desde el archivo:

```text
/etc/dhcp/ip.txt
```

Un resultado esperado es:

```text
[DHCP Client] Inicializando interfaz de red...
[2026-08-04T20:25:11Z] [DHCP Client] Estado de red: Asignado (IP: 192.168.100.6)
```

Para salir del seguimiento de logs:

```text
Ctrl + C
```

### 12. Verificar el ConfigMap

Ejecutar:

```bash
kubectl get configmap vm-test-dhcp \
-n default \
-o yaml
```

El resultado debe contener:

```yaml
data:
  ip.txt: 192.168.100.6
```

### 13. Eliminar la VirtualMachine

Ejecutar:

```bash
kubectl delete virtualmachine vm-test
```

El Finalizer interceptará la eliminación y liberará la dirección IP.

### 14. Comprobar que la IP fue liberada

Ejecutar:

```bash 
kubectl get ipaddresses.compute.sim.io ip-01 -n default -o yaml
```

Debe aparecer algo parecido a:
```bash

apiVersion: compute.sim.io/v1
kind: IPAddress
metadata:
  name: ip-01
  namespace: default
spec:
  addresses:
    - ip: 192.168.100.6
      status: free
      assignedTo: none

    - ip: 192.168.100.7
      status: free
      assignedTo: none
```

### 15. Comprobar la eliminación de los recursos secundarios

Ejecutar:

```bash
kubectl get pods
```

Después de unos segundos, debe mostrarse:

```text
No resources found in default namespace.
```

También se puede comprobar que el ConfigMap fue eliminado:

```bash
kubectl get configmaps
```

El ConfigMap `vm-test-dhcp` ya no debe aparecer.

