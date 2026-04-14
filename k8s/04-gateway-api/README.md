# Gateway API for `notes-service` in `csf-cluster`

Этот каталог устанавливает базовый HTTP-only вариант публикации `notes-app` через `Gateway API`.

Итоговая схема здесь такая:

`browser -> http://notes.csf.test -> minikube tunnel -> Gateway(80/HTTP) -> HTTPRoute -> Service/notes-app:8080`

TLS сюда специально не входит.
HTTPS и редирект `80 -> 443` вынесены в отдельный каталог [`/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/06-gateway-api-tls`](/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/06-gateway-api-tls/README.md), который применяется позже, после выпуска сертификатов.

## Что создаётся

- `GatewayClass eg`
  выбирает controller `Envoy Gateway`
- `Gateway notes-gateway`
  слушает только `80/HTTP`
- `HTTPRoute notes-app`
  отправляет HTTP-трафик в `Service notes-app:8080`

## Что должно уже существовать

Перед применением этого каталога должны быть готовы:

- `Minikube` профиль `csf-cluster`
- namespace `notes-app`
- `Service notes-app` в namespace `notes-app`

## Как применить

Из корня репозитория:

```bash
./k8s/04-gateway-api/deploy.sh
```

Скрипт:

- проверяет `minikube`
- устанавливает `Envoy Gateway`, если его ещё нет
- проверяет наличие `Service notes-app`
- применяет базовые HTTP-only ресурсы
- ждёт `Gateway Programmed=True`
- ждёт `Accepted=True` у `HTTPRoute`

## `minikube tunnel`

Для `LoadBalancer`-адреса gateway нужен отдельный процесс:

```bash
./k8s/04-gateway-api/tunnel.sh
```

## hosts-файл

После запуска tunnel узнай адрес:

```bash
./k8s/04-gateway-api/print-access.sh
```

Обычно нужно добавить строку вида:

```text
127.0.0.1 notes.csf.test
```

## Проверка

```bash
kubectl get gateway notes-gateway -n notes-app
kubectl get httproute notes-app -n notes-app
curl -I http://notes.csf.test
```

## Как включить TLS позже

1. Установить `cert-manager`
2. Выпустить `Secret notes-gateway-tls`
3. Применить `kubectl apply -k k8s/06-gateway-api-tls`

Подробности есть в:

- [`/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/05-cert-manager`](/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/05-cert-manager/README.md)
- [`/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/06-gateway-api-tls`](/Users/devijoe/Documents/volumes-statefulsets-gateway-api/k8s/06-gateway-api-tls/README.md)
