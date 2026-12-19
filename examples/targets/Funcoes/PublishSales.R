PublishSales <- function(enrichedSales){

  ## Confere a taxa de rejeicao antes de publicar
  LoggerPipelineBlock("Confere a taxa de rejeicao antes de publicar")
  Sys.sleep(2)

  ## Rejeicao acima do limite impede a publicacao; no cenario error ela passa do limite
  if(Sys.getenv("VOILA_TEST_SCENARIO") == "error"){
    cli_abort("Vendas rejeitadas acima do limite: 3.912 de 96.410 (4,06%), limite de 2%.")
  }

  ## Insere as vendas enriquecidas na tabela final
  LoggerPipelineBlock(
    "Insere as vendas enriquecidas na tabela final",
    SQL = paste(
      "INSERT /*+ APPEND */ INTO VT.SALES",
      "SELECT * FROM VT.SALES_STAGE WHERE DATA_REFERENCIA = DATE '2026-12-01'"
    ),
    ROWS = 19615L
  )

  # Vendas publicadas
  publishedSales <- enrichedSales |>
    mutate(
      TABLE_NAME = "VT.SALES",
      PUBLISHED_ROWS = 19615L
    )

  # Retorna a descricao da publicacao
  return(publishedSales)
}
####
## Fim
#
