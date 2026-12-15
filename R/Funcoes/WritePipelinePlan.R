WritePipelinePlan <- function(){

  ## Le a ordem das fases nas chamadas BuildPipeline<Fase>() do BuildPipeline
  LoggerPipelineBlock("Le a ordem das fases nas chamadas BuildPipeline<Fase>() do BuildPipeline")

  # Linhas do BuildPipeline
  buildLines <- readLines(
    con = file.path(dirname(tar_path_script()), "Funcoes", "BuildPipeline.R"),
    warn = FALSE
  )

  # Fases na ordem em que aparecem
  phaseOrder <- str_match(buildLines, "^\\s*BuildPipeline([A-Z][A-Za-z]*)[(][)]")[, 2L]
  phaseOrder <- phaseOrder[!is.na(phaseOrder)]
  Sys.sleep(2)

  ## Monta os passos com fase, etapa, operacao e dependencias, pelo texto das fases, onde
  ## cada no e "nome = Funcao(" e cada argumento e "parametro = target", um por linha
  LoggerPipelineBlock("Monta os passos com fase, etapa, operacao e dependencias")

  # Linhas das fases
  phaseLines <- ReadPipelinePhaseLines()

  # No e funcao das linhas que abrem um no
  nodeMatch <- str_match(
    phaseLines$LINE_TEXT,
    "^\\s*([A-Za-z_][A-Za-z0-9_]*) = ([A-Za-z_][A-Za-z0-9_]*)[(]"
  )

  # Target recebido nas linhas de argumento
  argumentMatch <- str_match(
    phaseLines$LINE_TEXT,
    "^\\s*[A-Za-z_][A-Za-z0-9_]* = ([A-Za-z_][A-Za-z0-9_]*),?$"
  )

  # Linhas com o no a que pertencem
  nodeLines <- phaseLines |>
    mutate(
      STEP = nodeMatch[, 2L],
      OPERATION = nodeMatch[, 3L],
      ARGUMENT = argumentMatch[, 2L],
      NODE = STEP
    ) |>
    group_by(PHASE) |>
    fill(NODE) |>
    ungroup()

  # Dependencias de cada no: argumentos que sao outros nos
  stepDepends <- nodeLines |>
    filter(!is.na(NODE), !is.na(ARGUMENT), ARGUMENT %in% STEP) |>
    summarise(DEPENDS = list(ARGUMENT), .by = NODE)

  # Passos na ordem das fases e das linhas
  pipelineSteps <- nodeLines |>
    filter(!is.na(STEP)) |>
    mutate(PHASE_ORDER = match(PHASE, phaseOrder)) |>
    arrange(PHASE_ORDER) |>
    left_join(
      y = stepDepends,
      by = c("STEP" = "NODE")
    ) |>
    mutate(DEPENDS = map(.x = DEPENDS, .f = function(stepDepend) I(as.character(stepDepend)))) |>
    select(STEP, OPERATION, PHASE, STAGE, DEPENDS)

  ## Os servicos sao declarados para a tela; o teste nao usa nenhum deles
  ## Monta o plano com o contexto da unidade, os servicos e as fontes
  LoggerPipelineBlock("Monta o plano com o contexto da unidade, os servicos e as fontes")
  pipelinePlan <- list(
    PLAN_VERSION = 1L,
    RUN = Sys.getenv("VOILA_TEST_RUN"),
    PROCESS = Sys.getenv("VOILA_TEST_PROCESS"),
    PIPELINE = Sys.getenv("VOILA_TEST_PIPELINE"),
    DETAIL = Sys.getenv("VOILA_TEST_DETAIL"),
    STORE = normalizePath(tar_path_store()),
    WORKERS = as.integer(Sys.getenv("VOILA_TEST_WORKERS")),
    SERVICES = list(
      list(NAME = "Oracle", VERSION = "19.32 EE", KIND = "db", STATE = "ativo"),
      list(NAME = "DuckDB", VERSION = "2.0.1", KIND = "engine", STATE = "ativo"),
      list(NAME = "Valkey", VERSION = "9.2.2", KIND = "kv", STATE = "ativo")
    ),
    SOURCES = list(
      ADAPTER = "targets",
      LOGGER = "logger/pipeline.log",
      TELEMETRY = "telemetry"
    ),
    STEPS = pipelineSteps
  )

  ## Grava o plano com nome temporario e renomeia, para o Voila nunca ler um plano pela metade
  LoggerPipelineBlock("Grava o plano com nome temporario e renomeia")

  # Arquivo do plano, o mesmo voila_pipeline_plan_file do voila.yaml
  filePlan <- Sys.getenv("VOILA_PIPELINE_PLAN_FILE")

  # Arquivo temporario na mesma pasta
  fileTemporary <- paste0(filePlan, ".tmp")

  # Gravacao do JSON
  write_json(
    x = pipelinePlan,
    path = fileTemporary,
    auto_unbox = TRUE,
    dataframe = "rows",
    pretty = TRUE
  )

  # Troca atomica do nome
  file.rename(
    from = fileTemporary,
    to = filePlan
  )

  # Retorna os passos gravados no plano
  return(pipelineSteps)
}
####
## Fim
#
