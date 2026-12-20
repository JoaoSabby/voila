BuildPipelineVerification <- function(){

  ## Monta os targets da fase Verification
  pipelineVerification <- tar_plan(

    ## Checking: arquivo de origem conferido antes de qualquer processamento

    # Gera o arquivo de origem sintetico e devolve sua descricao
    sourceFile = CheckSourceFile(),
    # Confere que o arquivo nao foi processado antes e devolve seu hash
    sourceHash = CheckSourceHash(
      sourceFile = sourceFile
    )
  )

  # Retorna a lista de targets da fase Verification para o BuildPipeline
  return(pipelineVerification)
}
####
## Fim
#
