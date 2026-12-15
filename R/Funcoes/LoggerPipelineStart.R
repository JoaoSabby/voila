LoggerPipelineStart <- function(){

  ## Configura o nivel, o layout e o arquivo do log

  # Registra a partir do nivel INFO
  log_threshold(INFO)

  # Uma linha JSON por registro, com instante, nivel e processo antes dos campos
  log_layout(layout_json_parser(
    fields = c(
      LOG_TIME = "time",
      LOG_LEVEL = "level",
      PROCESS_ID = "pid"
    )
  ))

  # Grava no arquivo do log na pasta logger do store, criada pela RunTestPipeline
  log_appender(appender_file(file.path(tar_path_store(), "logger", "pipeline.log")))

  ## Localiza o no em execucao no plano do pipeline

  # Linhas das fases, com fase e etapa de cada linha
  phaseLines <- ReadPipelinePhaseLines()

  # Linha do no em execucao, no formato "nome = Funcao("
  nodeLine <- phaseLines |>
    filter(str_detect(LINE_TEXT, paste0("^\\s*", tar_name(), " = [A-Za-z_][A-Za-z0-9_]*[(]"))) |>
    slice_head(n = 1L)

  ## Inclui em todo registro o processo, a fase e a etapa do no

  # Processo que chamou o pipeline, definido pela RunTestPipeline
  pipelineProcess <- Sys.getenv("VOILA_TEST_PROCESS")

  # Campos do contexto antes dos campos de cada registro
  log_formatter(function(..., .logcall = sys.call(), .topcall = sys.call(-1),
                         .topenv = parent.frame()){
    formatter_json(
      PROCESS = pipelineProcess,
      PHASE = nodeLine$PHASE,
      STAGE = nodeLine$STAGE,
      ...,
      .logcall = .logcall,
      .topcall = .topcall,
      .topenv = .topenv
    )
  })

  # Retorna ao concluir a configuracao
  return(invisible(TRUE))
}
####
## Fim
#
