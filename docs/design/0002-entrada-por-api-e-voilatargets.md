# Design doc 0002: entrada por API e pacote voilatargets

| Campo | Valor |
| :--- | :--- |
| Estado | Proposta |
| Versão alvo do Voilà | 1.2.0 |
| Versão alvo do voilatargets | 0.1.0 |
| Protocolo de entrada | v1 |

## 1. Objetivo

Hoje o pipeline avisa o Voilà gravando um arquivo de plano, que o Voilà vigia com inotify e
com uma conferência a cada 2 segundos. Este documento troca esse aviso por uma API HTTP com
protocolo de entrada versionado e cria o pacote R `voilatargets`, que liga um pipeline do
`targets` ao Voilà com poucas chamadas.

Ao final:

1. O Voilà recebe o plano e os eventos por `POST` em `/v1/`, com o mesmo JSON que já lê dos
   arquivos e as mesmas regras de validação.
2. O arquivo de plano continua aceito, sem mudança, como caminho de reserva e de compatibilidade.
3. Um projeto `targets` passa a precisar de duas chamadas do `voilatargets`, no lugar das
   funções de plano, log, erro e telemetria que hoje o `examples/targets` escreve à mão.
4. O protocolo pode ganhar campos sem quebrar clientes antigos, e uma mudança incompatível
   ganha outra versão do caminho, sem afetar quem usa a anterior.

## 2. Fora do escopo

- OpenTelemetry (OTLP) e OpenLineage como entrada. Podem virar adaptadores futuros (seção 8).
- Pipelines em outra máquina com o adaptador `targets`: o Voilà continua lendo o store do
  disco, e por isso roda na mesma máquina, como hoje.
- Heartbeat: na mesma máquina, o Voilà já confere o processo em `/proc` e marca como
  interrompido o pipeline sem atividade por 30 minutos.
- macOS e Windows: o daemon e a conferência de processo dependem do Linux.
- Publicação no CRAN (seção 7.1).
- Qualquer etapa em Python.

## 3. Princípios

- **Uma fonte de verdade por dado.** O estado de cada passo de um pipeline `targets` vem do
  store, que o próprio `targets` grava. A API leva o que o store não tem: o plano. Os eventos
  pela API servem aos pipelines fora do `targets`.
- **Mesma regra por qualquer caminho.** Plano por arquivo ou por `POST`, evento por linha do
  `events.jsonl` ou por `POST`: os dois caminhos chamam a mesma função de validação e de
  aplicação. Não há segunda implementação para divergir.
- **O monitor nunca derruba o pipeline.** Falha do Voilà vira aviso no log do pipeline, e o
  pipeline segue.
- **Contrato versionado e só aditivo.** Dentro da v1 só entram campos opcionais novos. O que
  quebra compatibilidade vai para a v2 (seção 5.7).
- **Só a API pública do `targets` e do `tarchetypes`.** O pacote R não lê campos internos dos
  objetos de target, que podem mudar entre versões.
- **Sem dependência nova no Go.** A API usa `net/http` e `encoding/json` da biblioteca padrão.

## 4. Visão geral

```mermaid
flowchart LR
  subgraph R["Processo R"]
    RP["RunPipeline()"] -->|"monta o plano"| M["tar_manifest + tar_network"]
    RP -->|"tar_make()"| T["targets + ganchos do voilatargets"]
  end
  RP -->|"POST /v1/plans"| V["Voilà"]
  RP -.->|"reserva: arquivo de plano"| F["voila_pipeline_plan_file"]
  F -.-> V
  T -->|"grava"| S["store: meta, progress, log, telemetria"]
  S -->|"lê"| V
  V -->|"SSE"| P["Página"]
```

1. `RunPipeline()` monta o plano a partir dos targets declarados e o envia ao Voilà.
2. O Voilà valida o plano, devolve um `PLAN_ID` e passa a acompanhar o store indicado em `STORE`.
3. `RunPipeline()` chama `tar_make()`. Os ganchos instalados por `MonitorPipeline()` gravam o
   log e a telemetria de cada nó nos caminhos que o plano declara.
4. O Voilà lê o store como já faz e envia o estado à página por SSE.

## 5. Protocolo de entrada v1

### 5.1 Transporte

- HTTP/1.1 no mesmo endereço e porta da página (`host` e `port` do `voila.yaml`).
- Corpo em UTF-8. Plano em `application/json`; eventos em `application/jsonl`
  (JSON Lines, um objeto por linha, como o `events.jsonl`).
- Corpo limitado a 1 MiB por requisição (`http.MaxBytesReader`). Acima disso, `413`.
- Tempo limite de leitura de 10 s no servidor. O cliente usa 2 s e não repete mais de duas vezes.

### 5.2 Rotas

| Rota | Corpo | Sucesso | Uso |
| :--- | :--- | :--- | :--- |
| `GET /v1/health` | nenhum | `200` | versão do Voilà e protocolos aceitos |
| `POST /v1/plans` | plano | `201` | substitui o pipeline acompanhado |
| `POST /v1/plans/{PLAN_ID}/events` | eventos | `202` | estados de pipeline com adaptador `events` |

As rotas atuais da página (`/api/state`, `/api/events`, `/api/object`, `/api/history`) não
mudam. O prefixo `/v1/` separa o protocolo de entrada das rotas internas da página.

### 5.3 Saúde

Resposta:

```json
{"VERSION": "1.2.0", "PROTOCOLS": ["v1"]}
```

O cliente confere se `v1` está em `PROTOCOLS` antes de enviar o plano. Se não estiver, ele
segue pelo arquivo de reserva e registra o motivo no log.

### 5.4 Plano

O corpo é o mesmo JSON do arquivo de plano (`PLAN_VERSION` 1, `RUN`, `PROCESS`, `PIPELINE`,
`DETAIL`, `STORE`, `WORKERS`, `SERVICES`, `SOURCES`, `STEPS`), lido pela mesma função que hoje
lê o arquivo, com os mesmos padrões e a mesma validação (`STORE` preenchido, adaptador
conhecido, passos sem repetição e dependências presentes no plano).

Resposta `201`:

```json
{"PLAN_ID": "9f2c4e1ab07d4c3e8a5b6d7e0f1a2b3c"}
```

`PLAN_ID` é gerado pelo Voilà (16 bytes de `crypto/rand` em hexadecimal) a cada plano
aceito e identifica aquele pipeline até o próximo plano. Um plano recebido por arquivo
também ganha um `PLAN_ID`, visível em `/api/state`.

### 5.5 Eventos

Cada linha é o `Event` atual (`TIME`, `STEP`, `STATE`, `SECONDS`, `ERROR`) com um campo novo:

| Campo | Tipo | Regra |
| :--- | :--- | :--- |
| `SEQ` | inteiro | crescente por pipeline; opcional no arquivo, obrigatório na API |

- O `PLAN_ID` da rota precisa ser o do pipeline acompanhado. Se não for, `409`: o evento é de
  um pipeline que já saiu da tela, e o cliente descarta.
- Um evento com `SEQ` menor ou igual ao último aplicado para aquele passo é ignorado. Assim o
  cliente pode repetir um envio sem risco: o mesmo evento duas vezes não muda nada, e um
  `dispatched` atrasado não desfaz um `completed`.
- A regra de estado é a do `events.jsonl`: o último evento de cada passo vale. Os eventos da
  API e as linhas do arquivo passam pela mesma função.
- Um lote é aceito inteiro ou recusado inteiro (`400`, com a linha que falhou).

### 5.6 Erros e segurança

- Todo erro responde `{"ERROR": "<mensagem>"}` com o código HTTP: `400` formato ou validação,
  `401` sem credencial, `404` rota, `409` `PLAN_ID` antigo, `413` corpo grande, `415` tipo de
  conteúdo errado.
- Com `host` em loopback (padrão `127.0.0.1`), a API não exige credencial, como a página.
- Nova chave opcional `voila_api_token_file` no `voila.yaml`: arquivo com um segredo que o
  cliente envia em `Authorization: Bearer <segredo>`. Com `host` fora do loopback, a chave é
  obrigatória, e o Voilà não sobe sem ela. A comparação usa `crypto/subtle`.

### 5.7 Evolução sem quebra

- **Campo novo:** só opcional, com valor padrão que mantém o comportamento anterior. O
  decodificador do Go já ignora campos desconhecidos, então um cliente novo funciona com um
  Voilà antigo e o contrário.
- **Mudança incompatível** (campo removido, sentido trocado, regra mais rígida): vai para
  `/v2/` e `PLAN_VERSION` 2. A `/v1/` continua aceita por pelo menos uma versão menor depois,
  e `PROTOCOLS` passa a listar as duas.
- **Exemplos de referência:** `internal/source/testdata/v1/` guarda planos e lotes de eventos
  válidos e inválidos. Os testes do Go leem cada um pelos dois caminhos (arquivo e API) e
  exigem o mesmo resultado. Um arquivo novo entra ali a cada campo novo.
- **Teste de contrato no pacote R:** o CI do `voilatargets` baixa o binário da versão do
  Voilà que ele declara, sobe o serviço e roda um pipeline pequeno contra a API real.

### 5.8 Mudanças no Go

- `internal/web`: as três rotas novas no mesmo `http.ServeMux`, com o limite de corpo, o tipo
  de conteúdo e a credencial.
- `internal/monitor`: o plano lido do arquivo e o plano recebido pela API entram pelo mesmo
  método, que gera o `PLAN_ID`. Os eventos da API entram pelo mesmo caminho das linhas do
  `events.jsonl`.
- `internal/source`: `Event` ganha `SEQ`; a regra de `SEQ` fica na função que já aplica os
  eventos.
- `internal/config`: a chave `voila_api_token_file`.
- A vigilância do arquivo de plano fica como está.

## 6. Distribuição do binário

| Arquivo da release | Alvo |
| :--- | :--- |
| `voila-<versão>-linux-amd64.tar.gz` | x86-64 com AVX-512 (`GOAMD64=v4`), como hoje |
| `voila-<versão>-linux-amd64-v1.tar.gz` | qualquer x86-64 |
| `voila-<versão>-linux-arm64.tar.gz` | ARM 64 bits |

Cada arquivo vem com o `.sha256`. O nome atual não muda, para não quebrar quem já baixa.
Os alvos novos são só outras combinações de `GOARCH` e `GOAMD64` no `release.yml`.

## 7. Pacote voilatargets

### 7.1 Distribuição

- Repositório próprio, `JoaoSabby/voilatargets`. O Voilà continua só em Go.
- O nome segue a convenção das extensões do `targets` (R Targetopia: `stantargets`,
  `jagstargets`).
- Instalação pelo GitHub ou pelo r-universe. O CRAN fica de fora: a política dele não aceita
  executável no pacote fonte, e o download de binário na primeira execução passa por uma
  revisão difícil.
- O binário do Voilà não vai dentro do pacote. `InstallVoila()` baixa a versão que o pacote
  declara, confere o SHA-256 e grava na pasta que o usuário configura. A pasta precisa ser
  confirmada pelo usuário, porque nada é gravado em disco sem local confirmado. Para servidor
  sem internet, a função aceita o arquivo `.tar.gz` já baixado.

### 7.2 Estrutura

O pacote segue o leiaute atual de pacotes R (`usethis`, `devtools`, `testthat` 3e, `roxygen2`
com Markdown e `pkgdown`), com classes S7.

```text
voilatargets/
├── DESCRIPTION              # Imports: S7, cli, glue, rlang, purrr, jsonlite, curl,
│                            #   callr, targets, tarchetypes, autometric, logger
├── NAMESPACE                # gerado pelo roxygen2
├── NEWS.md
├── _pkgdown.yml
├── air.toml                 # formatacao com o air
├── R/
│   ├── VoilaServer.R        # classe S7: binario, URL e segredo do servico
│   ├── VoilaPlan.R          # classe S7: plano, com a validacao do contrato v1
│   ├── VoilaStep.R          # classe S7: passo do plano
│   ├── InstallVoila.R       # baixa e confere o binario
│   ├── StartVoila.R         # voila start e espera o /v1/health
│   ├── StopVoila.R          # voila stop
│   ├── MonitorPipeline.R    # recebe as fases e aplica os ganchos
│   ├── RunPipeline.R        # monta e envia o plano e chama tar_make
│   ├── BuildVoilaPlan.R     # interna: VoilaPlan pelo tar_manifest e tar_network
│   ├── SendVoilaPlan.R      # interna: POST /v1/plans com reserva em arquivo
│   ├── ConvertPlanJson.R    # interna: VoilaPlan para o JSON do contrato
│   ├── HookBeforeNode.R     # interna: logger do processo do no
│   ├── HookOuterNode.R      # interna: erro no log e telemetria em volta do no
│   └── zzz.R                # .onLoad com S7::methods_register()
├── tests/testthat/
│   ├── _snaps/              # mensagens de erro conferidas por snapshot
│   ├── fixtures/            # exemplos do contrato v1, os mesmos do Voila
│   └── test-<Funcao>.R      # um arquivo de teste por arquivo de R/
└── vignettes/uso.qmd
```

### 7.3 Classes S7

As classes guardam o que precisa estar certo antes de sair do R. Um plano inválido falha no
R, com mensagem clara, e não vira um `400` no meio do pipeline.

| Classe | Propriedades | Validação |
| :--- | :--- | :--- |
| `VoilaStep` | `STEP`, `OPERATION`, `PHASE`, `STAGE`, `DEPENDS` | `STEP` com um único valor não vazio |
| `VoilaPlan` | `PLAN_VERSION`, `RUN`, `PROCESS`, `PIPELINE`, `DETAIL`, `STORE`, `WORKERS`, `SOURCES`, `STEPS` (lista de `VoilaStep`) | as mesmas regras do Go: `STORE` preenchido, adaptador conhecido, passos sem repetição, dependências presentes |
| `VoilaServer` | `binaryFile`, `configFile`, `url`, `tokenFile` | URL `http` ou `https`; arquivo do segredo existente quando informado |

- As propriedades de `VoilaStep` e `VoilaPlan` têm os nomes do contrato JSON, em maiúsculas,
  como os campos que espelham um contrato externo. A conversão para JSON não precisa de tabela
  de nomes.
- A regra de validação existe nos dois lados: no Go, que é a autoridade, e no R, para falhar
  cedo. Os mesmos exemplos de `fixtures/` (cópia de `internal/source/testdata/v1/`) rodam nos
  testes dos dois lados, e o teste de contrato contra o binário real pega qualquer diferença.
- `print()` de `VoilaPlan` mostra as fases e os passos, para conferir o plano antes de rodar.

### 7.4 Padrões de código

O pacote segue a skill de desenvolvimento R do projeto e o padrão atual de pacotes:

- Uma função por arquivo, com o nome da função. Funções em PascalCase com verbo + objeto,
  parâmetros e variáveis em camelCase.
- Sem `for`, `while` ou `repeat`, também nos testes: iteração com `purrr::map*` ou a família
  `apply`.
- Sem `sprintf`, `format`, `sub`, `gsub`, `regmatches`, `data.frame`, `<<-` ou `T`/`F`. Texto
  com `glue` e `stringi`; tabelas em `tibble`.
- Pipe nativo `|>`. Código formatado com `air format .`, até 100 colunas.
- Cada passo em um bloco com comentário `#`; os blocos do fluxo abrem com `##`, que formam o
  fluxo lógico do cabeçalho. Comentários sem acento.
- `return()` explícito, com uma variável ou `invisible(TRUE)`, precedido de comentário.
- Erros com `cli::cli_abort()`, uma mensagem glue com acentos e `call = caller_env()`. Nenhum
  aviso emitido e nenhum erro engolido.
- Todas as funções têm cabeçalho roxygen2 no padrão do projeto (`@title`, `@description`,
  `@param`, `@details` com o fluxo e as funções chamadas, `@returns`, `@examples`). As
  internas levam `@noRd`, para não entrar no índice do `pkgdown`. As públicas entram no
  `_pkgdown.yml`.
- Teste por arquivo em `tests/testthat/test-<Funcao>.R`. Mensagens de erro conferidas com
  `expect_snapshot(error = TRUE)`.
- Toda mudança visível ao usuário ganha um item no `NEWS.md`.
- Nenhuma referência a ferramentas de IA em arquivos do pacote.

### 7.5 Uso

No `_targets.R`, as fases entram com nome, na ordem do processo:

```r
MonitorPipeline(
  Verification = BuildPipelineVerification(),
  Extraction = BuildPipelineExtraction(),
  Preparation = BuildPipelinePreparation()
)
```

No script que executa, `RunPipeline()` substitui `tar_make()`:

```r
voilaServer <- StartVoila(configFile = "voila.yaml")
RunPipeline(
  voilaServer = voilaServer,
  run = "20261220T080000",
  pipeline = "vendas",
  detail = "loja 12"
)
```

### 7.6 Funções públicas

| Função | Faz | Devolve |
| :--- | :--- | :--- |
| `InstallVoila(version, binDir, archiveFile = NULL)` | baixa ou copia o binário e confere o SHA-256 | caminho do binário |
| `StartVoila(configFile)` | instala se faltar, roda `voila start`, espera o `/v1/health` | `VoilaServer` |
| `StopVoila(voilaServer)` | roda `voila stop` | `invisible(TRUE)` |
| `MonitorPipeline(...)` | recebe as fases nomeadas e aplica os ganchos a todos os nós | lista de targets |
| `RunPipeline(voilaServer, run, pipeline, detail)` | monta o `VoilaPlan`, envia e chama `tar_make()` | `invisible(TRUE)` |

`WORKERS` vem do controlador `crew` declarado em `tar_option_set()`. A URL e o arquivo do
segredo vêm do `voila.yaml` lido por `StartVoila()`.

### 7.7 Como o plano é montado

O `examples/targets` monta o plano lendo o texto do `BuildPipeline.R` com expressões regulares.
Uma mudança de formatação do código quebra o plano. O pacote troca isso pela API do `targets`:

| Campo do passo | Origem |
| :--- | :--- |
| `STEP` | nome do target (`tar_manifest`) |
| `OPERATION` | função chamada no comando, lida com `str2lang()` |
| `PHASE` | nome da fase em `MonitorPipeline()`, pelos nomes de `tar_select_names()` |
| `STAGE` | `description` do target, vazio quando não houver |
| `DEPENDS` | arestas entre targets (`tar_network(targets_only = TRUE)`) |

As duas leituras rodam juntas em um processo `callr`, para não carregar os pacotes do pipeline
na sessão de quem chama.

### 7.8 Ganchos

`MonitorPipeline()` aplica `tar_hook_before()` e `tar_hook_outer()` do `tarchetypes` a todos os
nós, com o que hoje está em `HookBeforeOperation`, `HookOuterOperation` e nas funções
`LoggerPipeline*` do exemplo: logger do processo, erro registrado no log e telemetria de CPU e
memória pelo `autometric`. Os arquivos vão para os caminhos de `SOURCES` do plano, que o
Voilà já lê.

### 7.9 Falhas

| Situação | Comportamento |
| :--- | :--- |
| Voilà fora do ar ou sem `v1` | grava o plano no `voila_pipeline_plan_file` (nome temporário e troca), registra no log e segue |
| `401` ou `400` | registra o erro no log, não grava reserva e segue |
| Erro em um nó | o gancho registra no log e repassa o erro ao `targets` |
| Pacote sem binário e sem internet | `StartVoila()` aborta com a mensagem de como usar `archiveFile` |

Nenhuma falha do Voilà interrompe o `tar_make()`.

## 8. Alternativas consideradas

- **Só o arquivo vigiado (hoje):** funciona sem rede, mas depende de inotify, que não dispara
  em NFS, de escrita com troca de nome e de conferência periódica. Fica como reserva.
- **Eventos de cada target pela API:** duplicaria o que o store já grava e criaria duas
  fontes para o mesmo estado. Fica para pipelines fora do `targets`.
- **OpenTelemetry (OTLP):** padrão de telemetria, com pacotes `otel` e `otelsdk` no CRAN. Um
  span só é enviado quando termina, então o Voilà não veria o passo em execução. Exige
  Protocol Buffers. Pode virar um adaptador de entrada na v2.
- **OpenLineage:** tem eventos de execução de jobs, mas foi feito para linhagem de dados e é
  verboso para este uso.
- **Socket Unix:** só local, sem ganho sobre HTTP em loopback, e sem uso pelo navegador.

## 9. Entregas

| Ordem | Entrega | Repositório |
| :--- | :--- | :--- |
| 1 | `SEQ`, `PLAN_ID` e exemplos em `testdata/v1` | voila |
| 2 | Rotas `/v1/`, limites e `voila_api_token_file` | voila |
| 3 | Alvos novos no `release.yml` | voila |
| 4 | README e `docs/ARCHITECTURE.md` com o protocolo | voila |
| 5 | `InstallVoila`, `StartVoila`, `StopVoila` | voilatargets |
| 6 | `MonitorPipeline`, ganchos e `RunPipeline` | voilatargets |
| 7 | Teste de contrato no CI e vignette | voilatargets |
| 8 | `examples/targets` passa a usar o `voilatargets` | voila |

## 10. Riscos

- **`description` como etapa:** hoje a etapa vem de comentários `##` no código das fases. O
  `tar_plan` com `nome = Funcao(...)` não aceita `description`, então quem quiser etapa usa
  `tar_target()` naquele nó.
- **Ganchos com `crew`:** o exemplo já roda os ganchos com workers do `crew`. O teste de
  contrato cobre isso com mais de um worker.
- **Porta exposta:** a API aceita escrita. Fora do loopback, sem segredo, o Voilà não sobe.

## 11. Critérios de aceite

1. O mesmo plano, por arquivo e por `POST /v1/plans`, produz o mesmo `/api/state`.
2. Repetir um lote de eventos não muda o estado; um evento com `SEQ` antigo é ignorado.
3. Evento com `PLAN_ID` antigo recebe `409`; corpo acima de 1 MiB recebe `413`.
4. Com `host: 0.0.0.0` e sem `voila_api_token_file`, `voila start` falha com mensagem clara.
5. Com o Voilà parado, `RunPipeline()` grava o plano de reserva, e o pipeline conclui.
6. O `examples/targets` roda os quatro cenários (concluído, erro, cancelado, pulado) com o
   `voilatargets`, sem `WritePipelinePlan`, `HookBeforeOperation` e `HookOuterOperation`.
7. Nenhuma dependência nova no `go.mod`.
