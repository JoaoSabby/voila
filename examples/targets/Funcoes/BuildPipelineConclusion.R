BuildPipelineConclusion <- function(){

  ## Monta os targets da fase Conclusion
  pipelineConclusion <- tar_plan(

    ## Cleaning: arquivos de trabalho removidos

    # Apaga a pasta de trabalho da unidade
    cleanedWork = CleanWorkFiles(
      publishedSales = publishedSales,
      publishedProfile = publishedProfile
    )
  )

  # Retorna a lista de targets da fase Conclusion para o BuildPipeline
  return(pipelineConclusion)
}
####
## Fim
#
