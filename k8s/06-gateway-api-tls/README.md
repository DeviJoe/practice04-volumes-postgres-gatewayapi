# Gateway API TLS overlay for `notes-service`

Этот каталог применяется после базового [`04-gateway-api`](/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/04-gateway-api/README.md) и после выпуска сертификатов через [`05-cert-manager`](/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/05-cert-manager/README.md).

Его задача:

- добавить в существующий `Gateway notes-gateway` listener `443/HTTPS`
- переключить основной `HTTPRoute notes-app` на `https` listener
- добавить `HTTPRoute` для редиректа `80 -> 443`

Итоговая схема:

`http://notes.csf.test -> 301 -> https://notes.csf.test -> Gateway(443/TLS) -> Service notes-app:8080`

## Что должно уже существовать

Перед применением этого каталога должны быть готовы:

- базовый `Gateway API` из `k8s/04-gateway-api`
- `Secret notes-gateway-tls` в namespace `notes-app`

## Как применить

```bash
./k8s/06-gateway-api-tls/deploy.sh
```

Этот скрипт:

- проверяет, что базовый `Gateway`, `GatewayClass` и `HTTPRoute` уже существуют
- проверяет наличие `Secret notes-gateway-tls`
- применяет TLS overlay через `kustomize`
- ждёт готовности `Gateway`
- ждёт `Accepted=True` у HTTPS route и redirect route

## Что именно меняется

- `patch-gateway-tls.yaml`
  добавляет HTTPS listener и ссылку на `Secret notes-gateway-tls`
- `patch-httproute-https.yaml`
  переводит основной route на listener `https`
- `redirect-httproute.yaml`
  создаёт redirect с HTTP на HTTPS

## Проверка

```bash
kubectl get gateway notes-gateway -n notes-app
kubectl get httproute notes-app notes-app-http-redirect -n notes-app
./k8s/06-gateway-api-tls/print-access.sh
curl -I http://notes.csf.test
curl -k https://notes.csf.test/healthz
```

Если локальный CA добавлен в доверенные сертификаты ОС, `curl -k` можно заменить на обычный `curl`.
