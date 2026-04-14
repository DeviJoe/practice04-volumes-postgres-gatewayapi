# volumes-statefulsets-gateway-api

Пошаговая инструкция по запуску стенда:

1. `k8s/01-postgres` - standalone PostgreSQL
2. удаление standalone PostgreSQL
3. `k8s/02-postgres-ha` - HA PostgreSQL на `Patroni + etcd + HAProxy`
4. `k8s/03-notes-deploy` - `notes-service`
5. `k8s/04-gateway-api` - базовый HTTP Gateway API
6. `k8s/05-cert-manager` - оператор и выпуск TLS сертификата
7. `k8s/06-gateway-api-tls` - переключение gateway на HTTPS

Инструкция ниже основана на реальном прогоне в кластере `minikube` профиля `csf-cluster`.

## Требования

- `kubectl`
- `minikube`
- `helm`
- запущенный профиль `minikube` с именем `csf-cluster`

Проверка:

```bash
minikube -p csf-cluster status
kubectl config current-context
```

Ожидаемый контекст: `csf-cluster`.

## Полная очистка стенда

Перед новым прогоном лучше удалить всё, что создавалось этим репозиторием:

```bash
kubectl delete -k k8s/06-gateway-api-tls --ignore-not-found=true
kubectl delete -k k8s/04-gateway-api --ignore-not-found=true
helm uninstall eg -n envoy-gateway-system || true
kubectl delete namespace notes-app envoy-gateway-system --ignore-not-found=true
```

Если namespace завис в `Terminating`, можно завершить удаление вручную:

```bash
kubectl get namespace notes-app -o json | jq '.spec.finalizers=[]' | kubectl replace --raw /api/v1/namespaces/notes-app/finalize -f -
kubectl get namespace envoy-gateway-system -o json | jq '.spec.finalizers=[]' | kubectl replace --raw /api/v1/namespaces/envoy-gateway-system/finalize -f -
```

## Шаг 1. Поднять standalone PostgreSQL

```bash
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/01-postgres/postgres.yaml
kubectl rollout status -n notes-app statefulset/postgres --timeout=5m
kubectl get all -n notes-app
kubectl get pvc -n notes-app
```

Проверка подключения:

```bash
kubectl exec -n notes-app postgres-0 -- sh -lc \
  'PGPASSWORD="change-me-before-prod" psql -U notes -d notes -c "select current_database(), current_user, version();"'
```

Ожидаемо:

- pod `postgres-0` в `Running`
- `statefulset/postgres` в `1/1`
- запрос к БД выполняется успешно

## Шаг 2. Удалить standalone PostgreSQL

Самый простой способ очистить этот этап целиком:

```bash
kubectl delete namespace notes-app --ignore-not-found=true
```

Дождись полного удаления namespace:

```bash
kubectl get namespace notes-app
```

Если снова зависнет в `Terminating`, используй `finalize` команду из блока очистки выше.

## Шаг 3. Поднять HA PostgreSQL

Развёртывание:

```bash
kubectl apply -k k8s/02-postgres-ha
kubectl rollout status -n notes-app statefulset/etcd --timeout=10m
kubectl rollout status -n notes-app statefulset/postgres-ha --timeout=15m
kubectl rollout status -n notes-app deployment/postgres-ha-proxy --timeout=10m
kubectl get all -n notes-app
```

Проверка ролей Patroni:

```bash
kubectl exec -n notes-app postgres-ha-0 -c patroni -- \
  patronictl -c /run/patroni/patroni.yaml list
```

Ожидаемо:

- `postgres-ha-0` имеет роль `Leader`
- `postgres-ha-1` имеет роль `Sync Standby`
- `postgres-ha-2` имеет роль `Replica`

Проверка подключения приложения через HAProxy:

```bash
kubectl exec -n notes-app postgres-ha-0 -c patroni -- bash -lc \
  'PGPASSWORD="change-me-notes" psql -h postgres-ha-proxy -p 5432 -U notes -d notes -c "select current_database(), current_user;"'
```

Проверка репликации на primary:

```bash
kubectl exec -n notes-app postgres-ha-0 -c patroni -- bash -lc \
  'PGPASSWORD="$POSTGRES_SUPERUSER_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_SUPERUSER" -d postgres -c "select application_name,state,sync_state,client_addr from pg_stat_replication order by application_name;"'
```

Ожидаемо:

- есть две реплики
- одна имеет `sync_state = sync`
- вторая имеет `sync_state = async`

## Шаг 4. Поднять notes-service

```bash
kubectl apply -k k8s/03-notes-deploy
kubectl rollout status -n notes-app deployment/notes-app --timeout=10m
kubectl get all -n notes-app
kubectl logs -n notes-app job/notes-app-migrate
kubectl logs -n notes-app deployment/notes-app --tail=200
```

Что должно получиться:

- `job/notes-app-migrate` завершён со статусом `Complete`
- оба pod `notes-app` в `Running`
- в логах приложения нет ошибок подключения к БД

Проверка HTTP изнутри кластера:

```bash
kubectl exec -n notes-app "$(kubectl get pod -n notes-app -l app=postgres-ha-proxy -o jsonpath='{.items[0].metadata.name}')" -- sh -lc \
  'wget -qO- http://notes-app:8080/healthz'
```

Ожидаемый ответ:

```json
{"status":"ok"}
```

## Шаг 5. Поднять базовый Gateway API

Установка controller и маршрутов:

```bash
./k8s/04-gateway-api/deploy.sh
```

В отдельном терминале подними туннель:

```bash
minikube -p csf-cluster tunnel --bind-address 127.0.0.1
```

Получить адрес gateway:

```bash
./k8s/04-gateway-api/print-access.sh
```

Ожидаемый адрес в локальной среде:

```text
127.0.0.1 notes.csf.test
```

Добавь строку в `/etc/hosts`:

```text
127.0.0.1 notes.csf.test
```

Проверка:

```bash
curl -i http://notes.csf.test/healthz
```

Если не хочется менять `/etc/hosts`, можно проверить так:

```bash
curl -i --resolve notes.csf.test:80:127.0.0.1 http://notes.csf.test/healthz
```

Ожидаемый ответ:

```http
HTTP/1.1 200 OK
```

После этого приложение доступно по HTTP, но ещё без TLS.

## Шаг 6. Установить cert-manager и выпустить TLS сертификат

Установка оператора:

```bash
kubectl apply -k k8s/05-cert-manager/01-operator
kubectl wait --for=condition=Available --timeout=5m deployment/cert-manager -n cert-manager
kubectl wait --for=condition=Available --timeout=5m deployment/cert-manager-webhook -n cert-manager
kubectl wait --for=condition=Available --timeout=5m deployment/cert-manager-cainjector -n cert-manager
```

Выпуск локального CA и сертификата для gateway:

```bash
kubectl apply -k k8s/05-cert-manager/02-pki
kubectl wait --for=condition=Ready --timeout=5m certificate/notes-local-ca -n notes-app
kubectl wait --for=condition=Ready --timeout=5m certificate/notes-gateway-tls -n notes-app
kubectl get issuer,certificate,secret -n notes-app
```

Ожидаемо:

- `issuer/notes-local-ca` в `Ready=True`
- `certificate/notes-gateway-tls` в `Ready=True`
- `secret/notes-gateway-tls` создан в `notes-app`

## Шаг 7. Переключить Gateway API на TLS

Применить TLS overlay:

```bash
./k8s/06-gateway-api-tls/deploy.sh
```

Проверки:

```bash
curl -I --resolve notes.csf.test:80:127.0.0.1 http://notes.csf.test
curl -k -i --resolve notes.csf.test:443:127.0.0.1 https://notes.csf.test/healthz
```

Ожидаемо:

- HTTP отвечает `301 Moved Permanently`
- HTTPS отвечает `200 OK`

После этого приложение доступно в браузере по адресу:

```text
https://notes.csf.test
```

## Короткий порядок запуска

Если нужен только быстрый сценарий без пояснений:

```bash
kubectl delete -k k8s/06-gateway-api-tls --ignore-not-found=true
kubectl delete -k k8s/04-gateway-api --ignore-not-found=true
helm uninstall eg -n envoy-gateway-system || true
kubectl delete namespace notes-app envoy-gateway-system --ignore-not-found=true

kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/01-postgres/postgres.yaml
kubectl rollout status -n notes-app statefulset/postgres --timeout=5m

kubectl delete namespace notes-app --ignore-not-found=true

kubectl apply -k k8s/02-postgres-ha
kubectl rollout status -n notes-app statefulset/etcd --timeout=10m
kubectl rollout status -n notes-app statefulset/postgres-ha --timeout=15m
kubectl rollout status -n notes-app deployment/postgres-ha-proxy --timeout=10m

kubectl apply -k k8s/03-notes-deploy
kubectl rollout status -n notes-app deployment/notes-app --timeout=10m

./k8s/04-gateway-api/deploy.sh
minikube -p csf-cluster tunnel --bind-address 127.0.0.1
./k8s/04-gateway-api/print-access.sh

kubectl apply -k k8s/05-cert-manager/01-operator
kubectl apply -k k8s/05-cert-manager/02-pki
./k8s/06-gateway-api-tls/deploy.sh
```

## Что было дополнительно исправлено

Во время прогона были внесены правки в манифесты `postgres-ha`:

- `postgres-ha` переведён на `OrderedReady`, чтобы избежать гонок при bootstrap
- для `etcd` и `postgres-ha` изменены имена `volumeClaimTemplates`, чтобы повторные прогоны в Minikube не цепляли старые данные
- `HAProxy` настроен на мягкий старт при ещё не готовых DNS-именах replica pod
