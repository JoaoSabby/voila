BuildPipelinePreparation <- function(){

  ## Monta os targets da fase Preparation
  pipelinePreparation <- tar_plan(

    ## Validating: vendas conferidas contra os clientes

    # Separa as vendas validas das rejeitadas
    validatedSales = ValidateSales(
      rawSales = rawSales,
      rawCustomers = rawCustomers,
      loadedSales = loadedSales
    ),

    ## Enriching: vendas enriquecidas e perfiladas em paralelo

    # Junta os dados do cliente a cada venda valida
    enrichedSales = EnrichSales(
      validatedSales = validatedSales,
      rawCustomers = rawCustomers
    ),
    # Calcula o perfil das colunas das vendas validas
    profileSales = ProfileSales(
      validatedSales = validatedSales
    )
  )

  # Retorna a lista de targets da fase Preparation para o BuildPipeline
  return(pipelinePreparation)
}
####
## Fim
#
