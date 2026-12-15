LoggerPipelineError <- function(nodeCommand){

  ## Identifica a chamada da funcao do no, para o log registrar o passo que falhou
  nodeCall <- substitute(nodeCommand)

  ## Avalia o comando do no e registra no log o erro que o interromper, sem trata-lo
  nodeResult <- tryCatch(
    expr = nodeCommand,
    error = function(nodeError){

      # Cancelamento pelo tar_cancel tambem chega como erro, mas nao e falha do no
      isCancel <- inherits(nodeError, "tar_condition_cancel")

      # Repassa o cancelamento ao targets sem registro de erro
      if(isCancel){
        stop(nodeError)
      }

      # Registra o erro com a funcao do no e a mensagem completa; uma falha na gravacao
      # avisa, para nao encobrir o erro do no
      tryCatch(
        expr = log_error(
          OPERATION = deparse1(nodeCall[[1L]]),
          ERROR_MESSAGE = conditionMessage(nodeError)
        ),
        error = function(loggerError){
          cli_warn("Falha ao gravar o erro do nó no log: {conditionMessage(loggerError)}")
        }
      )

      # Repassa o mesmo erro ao targets
      stop(nodeError)
    }
  )

  # Retorna o valor devolvido pelo comando do no
  return(nodeResult)
}
####
## Fim
#
