<p align="center"><img src="docs/marca.png" alt="Voilà" width="311"></p>

**Voilà** é uma ferramenta de monitoramento de pipelines em grafo acíclico dirigido (DAG),
escrita em Go. Ela acompanha, em uma página web, cada operação de um pipeline enquanto ele
roda: o que está executando, o que já terminou, o que falhou, o que foi pulado e o que vem a
seguir, com o consumo de CPU e de memória de cada passo e o log de cada bloco.

O Voilà não depende da linguagem que executa o pipeline. O painel recebe tudo por uma API HTTP
com protocolo versionado (v1): o plano do pipeline e os registros do andamento. Para o
[`targets`](https://docs.ropensci.org/targets/) do R, o comando `voila agent` lê o store, o log
e a telemetria na máquina do pipeline e envia ao painel, que pode estar em outra máquina.
Qualquer outra ferramenta usa a API direto. Um binário único serve a página, a API e o agente,
sem R, Node ou banco de dados rodando para alimentá-los.
As versões seguem o Versionamento Semântico e saem em
[Releases](https://github.com/JoaoSabby/voila/releases), com as mudanças no
[CHANGELOG.md](CHANGELOG.md). Como contribuir está em [CONTRIBUTING.md](CONTRIBUTING.md).

## Sobre o nome

O nome vem de [*Voilà*](https://www.lyrics.com/sublyric/163382/Barbara+Pravi/Voil%C3%A0),
canção de [Barbara Pravi](https://pt.wikipedia.org/wiki/Barbara_Pravi) que representou a França
no [Festival Eurovisão da Canção de 2021](https://pt.wikipedia.org/wiki/Festival_Eurovis%C3%A3o_da_Can%C3%A7%C3%A3o_2021).
A inspiração é a interpretação da jovem cantora neerlandesa
[Emma Kok](https://en.wikipedia.org/wiki/Emma_Kok), que cantou *Voilà* ao lado de
[André Rieu](https://pt.wikipedia.org/wiki/Andr%C3%A9_Rieu) e da
[Johann Strauss Orchestra](https://pt.wikipedia.org/wiki/Johann_Strauss_Orchestra), no
[concerto de verão de 2023](https://www.andrerieu.com/love-is-all-around) na
[praça Vrijthof](https://en.wikipedia.org/wiki/Vrijthof), em
[Maastricht](https://pt.wikipedia.org/wiki/Maastricht). Uma voz em que ninguém mais acreditava
cresce até tomar a praça inteira: é o que se espera de um monitor, que mostre, com clareza e no
momento certo, o trabalho acontecendo. *Voilà*: eis aqui.

## Telas

Pipeline em execução: a operação ativa em destaque, as vagas de execução paralela (workers),
os núcleos físicos da máquina, a trilha das fases e o log ao vivo.

![Pipeline em execução](docs/telas/1_execucao.png)

Falha: a operação que interrompeu o pipeline, a mensagem de erro e o que deixou de rodar.

![Pipeline com erro](docs/telas/2_erro.png)

Operação cancelada pelo próprio pipeline: o pipeline conclui sem carga e o motivo aparece no
painel.

![Pipeline concluído sem carga](docs/telas/3_cancelada.png)

Reexecução em que só uma operação estava desatualizada: as demais aparecem como puladas, em
cor própria.

![Operações puladas](docs/telas/4_pulada.png)

Detalhe de uma operação: tempo, pico de memória, CPU ao longo da execução, dependências e o
retorno gravado pelo nó.

![Detalhe da operação](docs/telas/5_detalhe.png)

Log com abas (tudo, blocos, SQL e erros) e o SQL aberto com realce de sintaxe.

![Log com SQL](docs/telas/6_log_sql.png)

Histórico dos pipelines processados, guardado fora do store.

![Pipelines processados](docs/telas/7_processados.png)

Sem pipeline em execução, a página mostra a tela de espera e o histórico.

![Tela de espera](docs/telas/8_espera.png)

## Como funciona

```mermaid
flowchart LR
  subgraph PM["Máquina do pipeline"]
    T["tar_make()"] -->|"grava"| S["store, log, telemetria, log do crew"]
    S -->|"lê"| AG["voila agent"]
    AG <-->|"fila local"| Q["spool.jsonl"]
  end
  subgraph SV["Máquina do painel (pode ser a mesma)"]
    V["voila serve"] -->|"SSE"| P["Página"]
  end
  AG -->|"PUT /v1/plans/{id}<br>POST /v1/plans/{id}/records"| V
```

1. O painel sobe uma vez, com o `voila.yaml`, e fica no ar. Sem pipeline, a página mostra a
   tela de espera e o histórico.
2. Antes de cada `tar_make()`, o pacote R [`voilatargets`](https://github.com/JoaoSabby/voilatargets)
   monta o plano a partir dos targets declarados e sobe `voila agent`. O pipeline não muda.
3. O agente envia o plano (`PUT /v1/plans/{PLAN_ID}`), lê o store, o log, a telemetria e o log
   dos workers a cada segundo, grava o que mudou na fila local e envia em lotes
   (`POST /v1/plans/{PLAN_ID}/records`). A cada 10 s manda um sinal de vida.
4. Um plano novo vira o pipeline em destaque. Os anteriores continuam recebendo registros até
   o fim deles, e o campo `RUN` agrupa os pipelines de uma mesma execução.
5. O pipeline termina quando todas as operações chegam a um estado final ou quando o agente
   envia o registro de fim. Sem registros por 60 s, ele aparece como interrompido; se os
   registros voltarem, a marca sai.
6. Ao terminar, o painel grava um retrato em `<voila_historical_dir>/<RUN>/<PIPELINE>.json`, fora
   do store. O conjunto `RUN` e `PIPELINE` identifica a execução: repeti-lo substitui o retrato.
   Espaço, `/`, `%` e letras acentuadas vão escapados no nome do arquivo, como numa URL
   (`2026 12` vira `2026%2012`), para nomes diferentes nunca caírem no mesmo arquivo.
7. O painel volta a esperar o próximo plano e só para com `voila stop`.

O painel não abre nenhum arquivo do pipeline. Se ele cair, o agente guarda os registros na fila
e reenvia quando ele voltar, e repetir um envio não muda o estado.

## Instalação

Cada release traz o binário do Linux já compilado, com a versão gravada, e o SHA-256 para
conferência. O mesmo binário é o painel e o agente.

| Arquivo | Alvo |
| :--- | :--- |
| `voila-<versão>-linux-amd64.tar.gz` | qualquer x86-64 |
| `voila-<versão>-linux-arm64.tar.gz` | ARM 64 bits |

```bash
tar -xzf voila-1.2.0-linux-amd64.tar.gz
./voila version
```

Para compilar, o repositório traz as dependências em `vendor/`, e a compilação não precisa de
acesso à internet (sem a gravação da versão, `voila version` mostra `dev`). Precisa do Go 1.26
ou mais novo, exigido pela biblioteca de Parquet:

```bash
go build -o voila ./cmd/voila
```

O resultado é um binário único, com a página, as fontes e os scripts embutidos. Para ganhar
desempenho numa CPU conhecida, compile com `GOAMD64=v3` (AVX2) ou `GOAMD64=v4` (AVX-512); o
binário só abre em CPU com aquele nível.

## Uso

```bash
voila start -config voila.yaml   # sobe o painel em segundo plano
voila status -config voila.yaml  # informa se o painel esta no ar
voila stop -config voila.yaml    # encerra o painel
voila serve -config voila.yaml   # roda em primeiro plano (padrao sem comando)
voila version
```

Sem `-config`, o Voilà procura `voila.yaml` na pasta atual. A página fica em
`http://<host>:<port>`. A página usa módulos ES com `importmap` e exige navegador atual
(Chrome, Edge ou Firefox de 2023 em diante).

O agente roda na máquina do pipeline. Com o `voilatargets`, ele é iniciado por
`tar_voila_start()`; à mão, o comando é:

```bash
voila agent -plan plano.json -store _targets -url http://127.0.0.1:8765 \
  -log-file logs/pipeline.log -telemetry-dir logs/telemetria -crew-log-dir logs/crew \
  [-token-file segredo.txt]
```

Uma fonte omitida fica desligada, e a página mostra o que houver. O agente espera o
`tar_make()` começar (até 10 minutos), acompanha até o fim e sai sozinho. A fila fica em
`<store>/voila/spool.jsonl`, com o último registro confirmado em `<store>/voila/spool.ack`.
Nenhuma falha do agente ou do painel interrompe o pipeline.

### voila.yaml

```yaml
# Pasta do historico, fora dos stores
voila_historical_dir: /dados/voila/historical

# Pasta para log do voila
voila_log_file: /dados/voila/log

# Endereco da pagina e da API (padrao: 127.0.0.1)
host: 127.0.0.1

# Porta da pagina e da API (padrao: 8765)
port: 8765

# Quantas execucoes (RUN) o historico guarda; 0 guarda todas (padrao: 50)
voila_history_runs: 50

# Obrigatorios fora do loopback: segredo da API e certificado TLS
# voila_api_token_file: /dados/voila/segredo.txt
# voila_tls_cert_file: /dados/voila/cert.pem
# voila_tls_key_file: /dados/voila/key.pem
```

As duas primeiras chaves são obrigatórias. Ao gravar um retrato, o Voilà apaga as pastas de
execução mais antigas do histórico além das `voila_history_runs` gravadas por último; só conta
como execução a pasta que guarda retratos. A pasta de log recebe `voila.log` e `voila.pid`.
Caminhos relativos são lidos a partir da pasta do `voila.yaml`.

Com `host` em loopback (`127.0.0.1`, `::1` ou `localhost`), a página e a API não exigem
credencial. Fora dele, o Voilà só sobe com `voila_api_token_file`, `voila_tls_cert_file` e
`voila_tls_key_file`: a página e a API passam a responder por HTTPS, e toda rota exige o segredo.
O agente envia `Authorization: Bearer <segredo>`; o navegador abre a janela de login, em que o
usuário é livre e a senha é o segredo.

### Protocolo de entrada v1

| Rota | Corpo | Sucesso | Uso |
| :--- | :--- | :--- | :--- |
| `GET /v1/health` | nenhum | `200` | versão, protocolos aceitos e registros ignorados |
| `GET /v1/plans/{PLAN_ID}` | nenhum | `200` | situação do plano |
| `PUT /v1/plans/{PLAN_ID}` | plano (`application/json`) | `200` | cria o plano ou aceita o mesmo plano repetido |
| `POST /v1/plans/{PLAN_ID}/records` | registros (`application/jsonl`) | `202` | andamento do pipeline |

O `PLAN_ID` é um UUID versão 4 escolhido pelo cliente. O corpo vai até 1 MiB. Todo erro
responde `{"ERROR": "<mensagem>"}`: `400` formato ou validação, `401` sem credencial, `404`
plano desconhecido (o painel reiniciou: repita o plano e a fila desde o `SEQ` 1), `409` outro
plano no mesmo `PLAN_ID` ou sequência fora de ordem (com `NEXT_SEQ`), `413` corpo grande e `415`
tipo de conteúdo errado.

O plano descreve o pipeline: identificação, serviços exibidos no cabeçalho e os passos com
fase, etapa e dependências. `RUN` e `PIPELINE` são obrigatórios, os passos não se repetem e
toda dependência está no plano.

```json
{
  "PLAN_ID": "3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18",
  "PLAN_VERSION": 1,
  "RUN": "20261215T073451",
  "PROCESS": "VoilaTest",
  "PIPELINE": "vendas",
  "WORKERS": 3,
  "SERVICES": [
    { "NAME": "Oracle", "VERSION": "19.32 EE", "KIND": "db", "STATE": "ativo" }
  ],
  "STEPS": [
    { "STEP": "sourceFile", "OPERATION": "CheckSourceFile",
      "PHASE": "Verification", "STAGE": "Checking", "DEPENDS": [] },
    { "STEP": "rawSales", "OPERATION": "ExtractSales",
      "PHASE": "Extraction", "STAGE": "Extracting", "DEPENDS": ["sourceFile"] }
  ]
}
```

A hierarquia exibida é **Process > Phase > Stage > Operation > Block**: o processo e o
pipeline vêm do plano, fase, etapa e operação vêm de cada passo, e os blocos vêm do log.
`KIND` escolhe o ícone do serviço (`db`, `engine` ou `kv`).

Os registros vão em [JSON Lines](https://jsonlines.org), um objeto por linha. Todo registro tem
`SEQ` (começa em 1 e cresce de 1 em 1 dentro do plano), `KIND` e `TIME` (RFC 3339 com fuso).
O lote é aplicado inteiro ou recusado inteiro, e um `SEQ` já aplicado é ignorado.

| `KIND` | Campos | Efeito |
| :--- | :--- | :--- |
| `step` | `STEP`, `STATE`, `SECONDS`, `BYTES`, `FORMAT`, `WARNINGS`, `ERROR` | estado do passo: `dispatched`, `completed`, `skipped`, `canceled` ou `errored` |
| `log` | `LINE` | linha do log, um objeto com os campos do log |
| `telemetry` | `STEP`, `PID`, `CPU`, `RSS` | amostra de CPU (% de um núcleo) e memória (bytes) |
| `object` | `STEP`, `COLUMNS`, `ROWS`, `NUM_ROWS` | prévia do retorno do nó, até 20 linhas |
| `worker_log` | `WORKER`, `STREAM`, `MESSAGE` | linha da saída de um worker |
| `alive` | `PID` | sinal de vida, a cada 10 s |
| `end` | `STATE` (`finished` ou `interrupted`) | fim do pipeline |

```json
{"SEQ": 7, "KIND": "step", "TIME": "2026-12-15T07:35:05-03:00", "STEP": "rawSales", "STATE": "completed", "SECONDS": 2.1}
```

Um `KIND` desconhecido é ignorado e contado em `IGNORED` no `/v1/health`. Dentro da v1 só
entram campos opcionais e tipos novos; uma mudança incompatível vai para `/v2/`. Os exemplos de
referência ficam em [`internal/protocol/testdata/v1`](internal/protocol/testdata/v1).

As horas seguem o fuso do ambiente (`TZ`) em que o agente e o servidor rodam: `LOG_TIME` sem fuso
é lido como hora local, e a página mostra a hora local do servidor, não a do navegador.

O log tem uma linha por bloco. Campos comuns: `LOG_TIME`, `LOG_LEVEL`, `PHASE`, `STAGE`,
`OPERATION` e `BLOCK`. Uma linha com `SQL` aparece na aba SQL (com `ROWS`, quando houver);
`LOG_LEVEL` igual a `ERROR` aparece na aba de erros, com `ERROR_MESSAGE`; `WARN` aparece como
aviso.

### Fontes lidas pelo agente

| Fonte | Caminho | Uso |
| :--- | :--- | :--- |
| Progresso (`targets`) | `<store>/meta/progress` | estado de cada passo |
| Metadados (`targets`) | `<store>/meta/meta` | tempo, tamanho, formato e erro de cada passo |
| Processo (`targets`) | `<store>/meta/process` | início e fim do `tar_make()` |
| Retorno do nó (`targets`) | `<store>/objects/<passo>` | primeiras linhas do retorno em Parquet |
| Log | `-log-file` | blocos, SQL, avisos e erros, em JSON Lines |
| Telemetria | `-telemetry-dir` | arquivos do `autometric` gravados pelo `crew_options_metrics()` |
| Log dos workers | `-crew-log-dir` | saída de cada worker do `crew_options_local()` |

Cada amostra do `autometric` traz, no campo de fase, o nome do target que o worker está
rodando: o agente usa esse campo para ligar a CPU e a memória ao passo certo. Em um passo
dinâmico (`pattern`), as amostras e o erro dos ramos aparecem no passo do plano. Amostra sem
fase é o worker ocioso. Linha do log que não é um objeto JSON é ignorada, com aviso no log do
agente.

### Atalhos da página

| Parâmetro | Efeito |
| :--- | :--- |
| `?detalhe=<operação>` | abre o detalhe da operação |
| `?foco=<operação>` | destaca a operação e suas dependências |
| `?aba=blk\|sql\|err\|w:<worker>` | abre o log na aba indicada (`w:` é a saída de um worker) |
| `?abrir=<operação>` | abre a última linha do log da operação |
| `?var=claro,compacto,trilha` | variações de tema e de densidade |

## Teste com Docker

A pasta [`examples/targets/`](examples/targets) traz um pipeline `targets` feito só para testar o Voilà. Ele segue a
hierarquia Process > Phase > Stage > Operation > Block, com cinco fases, e roda quatro
cenários em sequência, cada um ligado ao painel por `tar_voila_config_set()` e
`tar_voila_start()`:

| Pipeline | Cenário |
| :--- | :--- |
| `vendas` | conclui todas as operações |
| `clientes` | falha na publicação |
| `estoque` | a última operação se cancela e o pipeline conclui sem carga |
| `precos` | reexecução com uma operação desatualizada e as demais puladas |

Cada operação espera 2 segundos e registra blocos, SQL, avisos e erros no log. O plano
declara Oracle, DuckDB e Valkey para o cabeçalho, mas nenhum deles é instalado ou usado.

A imagem usa Oracle Linux 10 e o R 4.6.2, e instala o `voilatargets` com o código Go deste
repositório. O contêiner usa a rede do host, porque o painel fica em loopback, sem segredo
nem TLS:

```bash
docker build -f examples/targets/Dockerfile -t voila-teste .
docker run --rm --network host voila-teste
```

Abra `http://127.0.0.1:8765` e acompanhe os quatro pipelines. Ao fim, o histórico fica
disponível no botão **Processados**.

## Licença

Código sob a licença indicada em [LICENSE](LICENSE). As fontes IBM Plex são distribuídas sob a
SIL Open Font License 1.1 ([OFL.txt](internal/web/assets/vendor/fonts/OFL.txt)) e o
highlight.js sob a licença BSD-3-Clause
([highlight.LICENSE](internal/web/assets/vendor/highlight.LICENSE)). Preact, Preact Signals e htm
são distribuídos sob a licença MIT ([preact](internal/web/assets/vendor/preact/LICENSE),
[signals](internal/web/assets/vendor/signals/LICENSE), [htm](internal/web/assets/vendor/htm/LICENSE)).
