LoggerPipelineTelemetry <- function(nodeCommand){

  ## Monta o arquivo de telemetria do passo dentro do store

  # Nome do passo em execucao
  nodeName <- tar_name()

  # Pasta da telemetria no store
  pathTelemetry <- file.path(tar_path_store(), "telemetry")

  # Garante a pasta
  dir.create(
    path = pathTelemetry,
    recursive = TRUE,
    showWarnings = FALSE
  )

  # Arquivo do passo com o instante de inicio
  fileTelemetry <- file.path(
    pathTelemetry,
    paste0(nodeName, "_", str_remove_all(format_ISO8601(Sys.time()), "[-:]"), ".log")
  )

  ## Inicia o registro a cada segundo e garante o encerramento, mesmo com erro no passo
  log_start(
    path = fileTelemetry,
    seconds = 1L,
    pids = set_names(Sys.getpid(), nodeName)
  )
  on.exit(log_stop(), add = TRUE)

  ## Avalia o comando do passo
  nodeResult <- nodeCommand

  # Retorna o valor devolvido pelo comando do passo
  return(nodeResult)
}
####
## Fim
#
