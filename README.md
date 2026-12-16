# Clima por CEP com Observabilidade

Sistema distribuído em Go com dois microsserviços e rastreamento distribuído via OpenTelemetry + Zipkin.

```
Cliente ──POST──▶ Serviço A (:8080) ──GET──▶ Serviço B (:8081) ──▶ ViaCEP
                       │                          │            └─▶ WeatherAPI
                       └────── OTLP/gRPC ─────────┴──▶ OTEL Collector ──▶ Zipkin (:9411)
```

- **Serviço A (input):** recebe `POST` com `{"cep": "29902555"}`, valida (string com exatamente 8 dígitos) e encaminha ao Serviço B.
- **Serviço B (orquestração):** consulta o ViaCEP (cidade) e a WeatherAPI (temperatura) e retorna Celsius, Fahrenheit e Kelvin.
- **OTEL Collector:** recebe os spans por OTLP/gRPC e exporta para o Zipkin.

## Pré-requisitos

- Docker e Docker Compose
- Uma chave da [WeatherAPI](https://www.weatherapi.com/) (plano gratuito serve)

## Como executar

```bash
cp .env.example .env
# edite o .env e preencha WEATHER_API_KEY

docker compose up --build
```

Serviços expostos:

| Serviço | URL |
|---|---|
| Serviço A | http://localhost:8080 |
| Serviço B | http://localhost:8081 |
| Zipkin | http://localhost:9411 |

## Fazendo uma requisição ao Serviço A

```bash
curl -i -X POST http://localhost:8080/ \
  -H 'Content-Type: application/json' \
  -d '{"cep": "29902555"}'
```

Resposta de sucesso (`200 OK`):

```json
{"city": "Linhares", "temp_C": 28.5, "temp_F": 83.3, "temp_K": 301.5}
```

Fórmulas: `F = C × 1,8 + 32` e `K = C + 273`.

### Erros

| Status | Corpo | Quando |
|---|---|---|
| 422 | `invalid zipcode` | CEP que não é string ou não tem exatamente 8 dígitos |
| 404 | `can not find zipcode` | CEP com formato válido, mas inexistente |

```bash
curl -i -X POST http://localhost:8080/ -d '{"cep": "123"}'        # 422
curl -i -X POST http://localhost:8080/ -d '{"cep": 29902555}'     # 422 (número, não string)
curl -i -X POST http://localhost:8080/ -d '{"cep": "99999999"}'   # 404
```

## Visualizando os traços no Zipkin

1. Faça ao menos uma requisição de sucesso, como no exemplo acima.
2. Abra http://localhost:9411.
3. Clique em **Run Query** (ou filtre por `serviceName` = `service-a`).
4. Abra um traço para ver o fluxo completo:

   ```
   service-a  POST /
   └─ service-a  HTTP GET            (chamada ao Serviço B)
      └─ service-b  GET /weather/{cep}
         ├─ service-b  viacep.lookup       ← span manual (busca de CEP)
         │  └─ HTTP GET viacep.com.br
         └─ service-b  weatherapi.lookup   ← span manual (busca de temperatura)
            └─ HTTP GET api.weatherapi.com
   ```

Os spans manuais `viacep.lookup` e `weatherapi.lookup` medem o tempo de resposta de cada API externa.

## Estrutura

```
cmd/service-a/            Serviço A
cmd/service-b/            Serviço B
internal/telemetry/       Configuração do tracer OTEL (OTLP/gRPC)
internal/weather/         Clients ViaCEP/WeatherAPI e conversão de temperatura
otel-collector-config.yaml
docker-compose.yaml
```

## Testes

```bash
go test ./...
```
