# Imagem de teste do Voila: Oracle Linux 10 com R, o pipeline de teste desta pasta, o binario
# voila e o pacote voilatargets compilado com o codigo Go deste repositorio. Construir na raiz
# do repositorio:
#   docker build -f examples/targets/Dockerfile -t voila-teste .
#   docker run --rm --network host voila-teste
# e abrir http://127.0.0.1:8765

# Imagem base, trocavel para um espelho interno
ARG BASE_IMAGE=oraclelinux:10

# Compila o voila com as dependencias da pasta vendor e empacota o codigo Go no formato que o
# voilatargets compila na instalacao
FROM golang:1.26 AS voila
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -mod=vendor -o /voila ./cmd/voila \
 && tar -czf /voila.tar.gz --transform 's,^,voila-src/,' cmd internal vendor go.mod go.sum LICENSE

# Oracle Linux 10 com o R da Posit e os pacotes binarios do P3M
FROM ${BASE_IMAGE}
ARG R_VERSION=4.6.2
ARG VOILATARGETS_REF=main
RUN dnf install -y oracle-epel-release-el10 \
 && dnf config-manager --enable ol10_codeready_builder \
 && dnf install -y "https://cdn.posit.co/r/rhel-10/pkgs/R-${R_VERSION}-1-1.x86_64.rpm" \
 && dnf install -y libuv glpk tzdata \
 && dnf clean all \
 && ln -s "/opt/R/${R_VERSION}/bin/R" /usr/local/bin/R \
 && ln -s "/opt/R/${R_VERSION}/bin/Rscript" /usr/local/bin/Rscript
COPY examples/targets/install_packages.R /tmp/install_packages.R
RUN Rscript /tmp/install_packages.R && rm /tmp/install_packages.R

# voilatargets do GitHub, com o codigo Go deste repositorio no lugar do que vem no pacote; o Go
# fica na imagem porque o pacote compila o Voila na instalacao
COPY --from=voila /usr/local/go /usr/local/go
COPY --from=voila /voila.tar.gz /tmp/voila.tar.gz
ENV PATH=/usr/local/go/bin:${PATH}
RUN curl -fsSL "https://github.com/JoaoSabby/voilatargets/archive/${VOILATARGETS_REF}.tar.gz" | tar -xz -C /tmp \
 && cp /tmp/voila.tar.gz /tmp/voilatargets-*/src/voila.tar.gz \
 && R CMD INSTALL /tmp/voilatargets-* \
 && rm -rf /tmp/voilatargets-* /tmp/voila.tar.gz

COPY --from=voila /voila /usr/local/bin/voila
COPY examples/targets /app
# Fuso do teste; o R e o voila obedecem ao TZ do ambiente
ENV TZ=America/Sao_Paulo
ENV VOILA_URL=http://127.0.0.1:8765
WORKDIR /app
CMD ["bash", "/app/run_test.sh"]
