BuildPipelineIntegration <- function(){

  ## Monta os targets da fase Integration
  pipelineIntegration <- tar_plan(

    ## Publishing: resultados gravados no destino

    # Publica as vendas enriquecidas
    publishedSales = PublishSales(
      enrichedSales = enrichedSales
    ),
    # Publica o perfil das colunas
    publishedProfile = PublishProfile(
      profileSales = profileSales
    )
  )

  # Retorna a lista de targets da fase Integration para o BuildPipeline
  return(pipelineIntegration)
}
####
## Fim
#
