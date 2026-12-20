RunTestPipeline <- function(storeRoot, testRun, testPipeline, testScenario){

  ## Valida o cenario pedido

  # Cenarios conhecidos pelo pipeline de teste
  knownScenarios <- c("success", "error", "cancel", "skip")

  # Cenario fora da lista impede a execucao
  if(!testScenario %in% knownScenarios){
    cli_abort("Cenário de teste desconhecido: {testScenario}.")
  }

  ## Monta o store da unidade na raiz, no formato <pipeline>/<AAAAMMDD>

  # Mes de referencia da unidade
  testDetail <- floor_date(today(), unit = "month")

  # Pasta do store
  storePipeline <- file.path(
    storeRoot,
    testPipeline,
    str_remove_all(as.character(testDetail), "-")
  )

  ## Apaga o store anterior, pois toda execucao comeca do zero
  tar_destroy(
    destroy = "all",
    ask = FALSE,
    store = storePipeline
  )

  ## Cria as pastas do log, da telemetria e da saida dos workers antes de os nos gravarem nelas

  # Pastas dentro do store da unidade
  pathLogger <- file.path(storePipeline, "logger")
  pathTelemetry <- file.path(storePipeline, "telemetry")
  pathCrewLog <- file.path(storePipeline, "crew")

  # Garante as pastas
  walk(
    .x = c(pathLogger, pathTelemetry, pathCrewLog),
    .f = dir.create,
    recursive = TRUE,
    showWarnings = FALSE
  )

  ## Liga a unidade ao Voila: o voilatargets monta o plano e sobe o agente, que acompanha o
  ## tar_make sem nenhuma mudanca no pipeline

  # Fase de cada no, lida dos arquivos BuildPipeline<Fase>, onde cada no e "nome = Funcao("
  phaseLines <- ReadPipelinePhaseLines()
  nodeNames <- str_match(
    phaseLines$LINE_TEXT,
    "^\\s*([A-Za-z_][A-Za-z0-9_]*) = [A-Za-z_][A-Za-z0-9_]*[(]"
  )[, 2L]
  pipelinePhases <- split(
    x = nodeNames[!is.na(nodeNames)],
    f = phaseLines$PHASE[!is.na(nodeNames)]
  )

  # Caminhos e identificacao da unidade; run agrupa as quatro unidades no historico
  tar_voila_config_set(
    tar_voila_targets_store = storePipeline,
    tar_voila_targets_crew_log_dir = pathCrewLog,
    tar_voila_logger_file = file.path(pathLogger, "pipeline.log"),
    tar_voila_autometric_dir = pathTelemetry,
    tar_voila_run_id = testRun,
    tar_voila_pipeline_name = testPipeline,
    phases = pipelinePhases
  )

  ## Define o contexto lido pelos nos nos processos do crew

  # Variaveis de ambiente herdadas pelos workers
  testEnvironment <- c(
    VOILA_TEST_PROCESS = "VoilaTest",
    VOILA_TEST_RUN = testRun,
    VOILA_TEST_PIPELINE = testPipeline,
    VOILA_TEST_TELEMETRY = pathTelemetry,
    VOILA_TEST_CREW_LOG = pathCrewLog,
    VOILA_TEST_SCENARIO = testScenario,
    VOILA_TEST_WORKERS = "3"
  )

  ## Sobe o agente do Voila; o plano le o _targets.R com o mesmo ambiente do tar_make
  with_envvar(
    new = testEnvironment,
    code = tar_voila_start()
  )

  ## Executa o pipeline; o erro do cenario error e esperado e nao interrompe os demais
  with_envvar(
    new = testEnvironment,
    code = tryCatch(
      expr = tar_make(store = storePipeline),
      error = function(pipelineError){
        cli_inform("Unidade {testPipeline} terminou com erro: {conditionMessage(pipelineError)}")
      }
    )
  )

  ## No cenario skip, invalida um passo e executa de novo: os demais ficam pulados

  # Cenario sem reexecucao termina aqui
  if(testScenario != "skip"){
    return(invisible(TRUE))
  }

  # Passo que volta a rodar
  tar_invalidate(
    names = "profileSales",
    store = storePipeline
  )

  # Segunda execucao no mesmo store, com um agente novo; o mesmo run e pipeline substituem o
  # retrato da primeira no historico
  with_envvar(
    new = testEnvironment,
    code = tar_voila_start()
  )
  with_envvar(
    new = testEnvironment,
    code = tar_make(store = storePipeline)
  )

  # Retorna ao concluir a unidade
  return(invisible(TRUE))
}
####
## Fim
#
