LoggerPipelineBlock <- function(blockDescription, ..., logLevel = INFO){

  ## Registra somente dentro de um pipeline em execucao, onde o logger esta configurado
  if(!tar_active()){
    return(FALSE)
  }

  ## Identifica a funcao que executa o bloco

  # Chamada da funcao, com os argumentos pelo nome
  operationCall <- match.call(
    definition = sys.function(-1L),
    call = sys.call(-1L)
  )

  # Nome da funcao
  operationName <- deparse1(operationCall[[1L]])

  # Argumentos como escritos na chamada, sem avaliar seus valores
  operationParameters <- map(
    .x = as.list(operationCall)[-1L],
    .f = deparse1
  )

  ## Grava o registro do bloco, com os campos extras (SQL, ROWS, TABLE_NAME...); uma falha
  ## na gravacao avisa e o processo segue
  tryCatch(
    expr = log_level(
      logLevel,
      OPERATION = operationName,
      PARAMETERS = operationParameters,
      BLOCK = blockDescription,
      ...
    ),
    error = function(loggerError){
      cli_warn("Falha ao gravar o registro do bloco no log: {conditionMessage(loggerError)}")
    }
  )

  # Retorna ao concluir o registro
  return(invisible(TRUE))
}
####
## Fim
#
