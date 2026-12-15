PublishProfile <- function(profileSales){

  ## Grava o perfil das colunas na tabela de qualidade
  LoggerPipelineBlock(
    "Grava o perfil das colunas na tabela de qualidade",
    TABLE_NAME = "VT.DQ_PROFILE_COLUMN",
    TRUNCATE = FALSE,
    ROWS = 5L
  )
  Sys.sleep(2)

  # Perfil publicado
  publishedProfile <- profileSales |>
    mutate(TABLE_NAME = "VT.DQ_PROFILE_COLUMN")

  # Retorna o perfil publicado
  return(publishedProfile)
}
####
## Fim
#
