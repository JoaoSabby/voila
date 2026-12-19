BuildPipelineExtraction <- function(){

  ## Monta os targets da fase Extraction
  pipelineExtraction <- tar_plan(

    ## Extracting: arquivos de vendas e clientes lidos em paralelo

    # Le as vendas do arquivo de origem
    rawSales = ExtractSales(
      sourceFile = sourceFile,
      sourceHash = sourceHash
    ),
    # Le os clientes do arquivo de origem
    rawCustomers = ExtractCustomers(
      sourceFile = sourceFile,
      sourceHash = sourceHash
    ),

    ## Loading: vendas carregadas no motor de processamento

    # Carrega as vendas e devolve a contagem por loja
    loadedSales = LoadSales(
      rawSales = rawSales
    )
  )

  # Retorna a lista de targets da fase Extraction para o BuildPipeline
  return(pipelineExtraction)
}
####
## Fim
#
