# Cert-Manager and Local PKI for `notes-service`

Этот каталог добавляет в проект управляемые TLS-сертификаты через `cert-manager`.
Установка разбита на два независимых `kustomize`-набора:

- `01-operator/`
  устанавливает сам оператор `cert-manager`
- `02-pki/`
  создаёт локальный CA и серверный сертификат для `notes.csf.test`

## Что такое `cert-manager`

`cert-manager` это Kubernetes-оператор для выпуска и продления сертификатов.

Он следит за ресурсами:

- `Issuer` и `ClusterIssuer`
  описывают, кто именно подписывает сертификаты
- `Certificate`
  описывает, какой сертификат нужен, для каких DNS-имён и в какой `Secret` его положить

Когда `Certificate` становится `Ready=True`, `cert-manager` автоматически создаёт или обновляет Kubernetes `Secret` с сертификатом и приватным ключом.

## Что такое CA, сертификат и приватный ключ

- `CA` (`Certificate Authority`)
  это удостоверяющий центр, который подписывает другие сертификаты
- сертификат
  это публичный документ с именем сервиса, публичным ключом, сроком действия и подписью CA
- приватный ключ
  это секретная часть пары ключей; он нужен серверу, чтобы доказывать владение сертификатом и устанавливать TLS-сессию

В нашей схеме цепочка такая:

1. `Issuer notes-selfsigned-bootstrap` выпускает самоподписанный корневой CA
2. `Certificate notes-local-ca` создаёт корневой сертификат и приватный ключ в `Secret notes-local-ca-secret`
3. `Issuer notes-local-ca` начинает использовать этот CA для подписи обычных сертификатов
4. `Certificate notes-gateway-tls` выпускает TLS-сертификат для `notes.csf.test` и кладёт его в `Secret notes-gateway-tls`
5. `Gateway` на `443` использует `Secret notes-gateway-tls` для TLS termination

## Что создаётся в этом каталоге

### `01-operator/`

`01-operator/kustomization.yaml` подтягивает официальный статический манифест `cert-manager` версии `v1.20.0` из GitHub release и устанавливает:

- CRD `cert-manager.io`
- controller
- webhook
- cainjector

### `02-pki/`

`02-pki/` создаёт namespaced PKI в `notes-app`:

- `Issuer notes-selfsigned-bootstrap`
- `Certificate notes-local-ca`
- `Issuer notes-local-ca`
- `Certificate notes-gateway-tls`

Это удобно для локального dev-стенда:

- CA живёт рядом с приложением
- TLS secret лежит в том же namespace, что и `Gateway`
- ничего не нужно выпускать вручную через `openssl`

## Как установить через `kustomize`

Из корня репозитория:

```bash
kubectl apply -k k8s/05-cert-manager/01-operator
kubectl wait --for=condition=Available --timeout=5m deployment/cert-manager -n cert-manager
kubectl wait --for=condition=Available --timeout=5m deployment/cert-manager-webhook -n cert-manager
kubectl wait --for=condition=Available --timeout=5m deployment/cert-manager-cainjector -n cert-manager
```

После этого выпустить локальный CA и серверный сертификат:

```bash
kubectl apply -k k8s/05-cert-manager/02-pki
kubectl wait --for=condition=Ready --timeout=5m certificate/notes-local-ca -n notes-app
kubectl wait --for=condition=Ready --timeout=5m certificate/notes-gateway-tls -n notes-app
```

Проверка:

```bash
kubectl get issuer -n notes-app
kubectl get certificate -n notes-app
kubectl get secret notes-local-ca-secret notes-gateway-tls -n notes-app
```

## Где лежат выпущенные сертификаты

Основные секреты:

- `Secret notes-local-ca-secret` в namespace `notes-app`
  хранит корневой CA и его приватный ключ
- `Secret notes-gateway-tls` в namespace `notes-app`
  хранит серверный сертификат для `notes.csf.test` и приватный ключ

Посмотреть YAML секрета:

```bash
kubectl get secret notes-gateway-tls -n notes-app -o yaml
kubectl get secret notes-local-ca-secret -n notes-app -o yaml
```

Посмотреть состав данных:

```bash
kubectl get secret notes-gateway-tls -n notes-app -o jsonpath='{.data}' | jq
kubectl get secret notes-local-ca-secret -n notes-app -o jsonpath='{.data}' | jq
```

Обычно внутри будут такие ключи:

- `tls.crt`
  сертификат
- `tls.key`
  приватный ключ
- `ca.crt`
  цепочка CA для выданного leaf-сертификата, если она была добавлена `cert-manager`

## Как доверять локальному CA

Так как CA самоподписанный и локальный, браузер по умолчанию ему не доверяет.
Есть два варианта:

- для быстрой проверки использовать `curl -k` и открыть сайт с предупреждением браузера
- импортировать корневой сертификат из `notes-local-ca-secret` в локальное хранилище доверенных сертификатов ОС

Выгрузить CA-сертификат:

```bash
kubectl get secret notes-local-ca-secret -n notes-app -o jsonpath='{.data.tls\.crt}' | base64 --decode
```

Это именно публичный корневой сертификат.
Приватный ключ CA импортировать в доверенное хранилище не нужно и нельзя.

## Как это связано с `Gateway API`

`Gateway` ожидает `Secret` с TLS-материалом в том же namespace.
В нашем случае это:

- `notes-app/notes-gateway-tls`

Когда `cert-manager` перевыпустит сертификат, он обновит `Secret`, а dataplane продолжит использовать актуальный сертификат без ручной генерации файлов.
