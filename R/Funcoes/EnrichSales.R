EnrichSales <- function(validatedSales, rawCustomers){

  ## Le do cache a tabela de segmentos vigente
  LoggerPipelineBlock(
    "Le do cache a tabela de segmentos vigente",
    KEY = "vt:segment:2026-12",
    ROWS = 3L
  )

  ## Junta o segmento do cliente a cada venda valida
  LoggerPipelineBlock(
    "Junta o segmento do cliente a cada venda valida",
    SQL = paste(
      "CREATE OR REPLACE TABLE dk.WORK.SALES_ENRICHED AS",
      "SELECT v.*, c.CUSTOMER_SEGMENT FROM dk.WORK.SALES_VALID v",
      "JOIN dk.WORK.CUSTOMERS_RAW c USING (CUSTOMER_ID) WHERE v.IS_VALID"
    ),
    ROWS = 19615L
  )
  Sys.sleep(2)

  # Vendas enriquecidas
  enrichedSales <- validatedSales |>
    mutate(TABLE_NAME = "SALES_ENRICHED")

  # Retorna a descricao das vendas enriquecidas
  return(enrichedSales)
}
####
## Fim
#
