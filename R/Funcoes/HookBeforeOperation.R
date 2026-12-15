HookBeforeOperation <- function(){

  ## Configura o logger do processo que executa a operacao
  LoggerPipelineStart()

  ## Registra o bloco deste hook, depois do logger configurado para o no
  LoggerPipelineBlock("Configura o logger do processo que executa a operacao")

  # Retorna ao concluir a preparacao do processo
  return(invisible(TRUE))
}
####
## Fim
#
