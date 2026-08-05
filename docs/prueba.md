# Evidencias de funcionamiento

## 1. Estado inicial del IP Pool

Antes de crear la VirtualMachine, la dirección
`192.168.100.6` se encuentra disponible.

```bash

kubectl apply \
-f config/samples/compute_v1_ipaddress.yaml

kubectl get ipaddress ip-01 -n default -o yaml
```

![IP Pool inicial](evidencias/01-ip-pool-inicial.png)

## 2. VirtualMachine en estado Bound

Después de crear la VirtualMachine, el controlador asigna
la dirección IP y actualiza su estado.

```bash
kubectl apply \
-f config/samples/compute_v1_virtualmachine.yaml
## verificar que la VirtualMachine
kubectl get vm vm-test -o yaml
```

![VirtualMachine creada](evidencias/02-vm-creada.png)
![VirtualMachine asignada](evidencias/03-vm-asignada.png)

## 3. Pod en ejecución

El controlador crea automáticamente el Pod y este permanece
en ejecución sin reinicios.

```bash
kubectl get pods
```

![Pod corriendo](evidencias/04-pod-corriendo.png)

## 4. Logs del cliente DHCP

El Pod lee la dirección IP desde el archivo
`/etc/dhcp/ip.txt`.

```bash
kubectl get ipaddresses.compute.sim.io ip-01 -n default -o yaml

kubectl logs -f pod/vm-test-dhcp
```

![Logs DHCP](evidencias/04-logs-dhcp.png)
![Ip asignada](evidencias/04-ip-asignada.png)

## 5. ConfigMap actualizado


El ConfigMap contiene la dirección IP asignada.

```bash
kubectl get configmap vm-test-dhcp -n default -o yaml
```

![ConfigMap](evidencias/05-configmap.png)

## 6. Liberación de la IP

Después de eliminar la VirtualMachine, la dirección IP vuelve
al estado `free`.

```bash
kubectl delete vm vm-test
kubectl get ipaddresses.compute.sim.io ip-01 -n default -o yaml
```

![Recursos eliminados](evidencias/07-recursos-eliminados.png)
![IP liberada](evidencias/06-ip-liberada.png)

## 7. Eliminación de recursos secundarios

El Pod y el ConfigMap asociados a la VirtualMachine son
eliminados correctamente.

```bash
kubectl get pods
kubectl get configmaps
```

![Pod eliminado](evidencias/07-recursos-eliminados_1.png)
![ConfigMap eliminado](evidencias/07-recursos-eliminados_2.png)
