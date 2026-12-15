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

  ## Cria a pasta do log antes de os nos gravarem nela
  dir.create(
    path = file.path(storePipeline, "logger"),
    recursive = TRUE,
    showWarnings = FALSE
  )

  ## Define o contexto lido pelos nos nos processos do crew

  # Variaveis de ambiente herdadas pelos workers
  testEnvironment <- c(
    VOILA_TEST_PROCESS = "VoilaTest",
    VOILA_TEST_RUN = testRun,
    VOILA_TEST_PIPELINE = testPipeline,
    VOILA_TEST_DETAIL = as.character(testDetail),
    VOILA_TEST_SCENARIO = testScenario,
    VOILA_TEST_WORKERS = "3"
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

  # Passos que voltam a rodar; o plano e regravado para o monitor ver a nova execucao
  tar_invalidate(
    names = c("pipelinePlan", "profileSales"),
    store = storePipeline
  )

  # Segunda execucao no mesmo store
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
