# Manual de uso — NetWatch Go

NetWatch Go é um MVP didático em Go para cadastrar equipamentos e acompanhar a disponibilidade de uma porta TCP. Inclui painel web, API REST, armazenamento local em JSON, verificações periódicas e histórico recente por dispositivo.

## Funcionalidades

- Cadastro de roteadores, switches, servidores, impressoras, access points e outros dispositivos.
- Verificação da conexão TCP na porta configurada. Não é ping ICMP nem varredura de portas.
- Status online/offline, latência aproximada e horário da última verificação.
- Verificação manual, inclusive para dispositivos cujo monitoramento periódico está desativado.
- Monitoramento periódico configurável entre 5 e 3600 segundos.
- Histórico dos últimos 20 resultados por dispositivo, pesquisa, exclusão e resumo da rede.

## Requisitos

- Go 1.22 ou superior.
- Conectividade de rede entre a máquina que executa o NetWatch e os equipamentos monitorados.

## Executar

Na pasta raiz do projeto:

~~~bash
go run .
~~~

Acesse http://127.0.0.1:8080 no navegador. Os dados são armazenados em data/devices.json.

Para compilar:

~~~bash
go build -o netwatch .
~~~

No Windows PowerShell:

~~~powershell
go run .
go build -o netwatch.exe .
~~~

## Variáveis de ambiente

- NETWATCH_ADDR: endereço e porta de escuta. O padrão é 127.0.0.1:8080, limitado ao acesso local.
- NETWATCH_DATA: caminho do arquivo JSON. O padrão é data/devices.json.

Exemplo Linux/macOS:

~~~bash
NETWATCH_ADDR=127.0.0.1:8080 NETWATCH_DATA=./data/devices.json go run .
~~~

Para acesso a partir de outras máquinas da rede, configure NETWATCH_ADDR=0.0.0.0:8080 somente em uma rede confiável e restrinja a porta no firewall. Esta versão não possui autenticação, TLS ou controle de usuários. Não exponha o painel diretamente à internet.

## Cadastrar um dispositivo

No painel, selecione **Adicionar dispositivo** e informe:

- **Nome:** identificação amigável, por exemplo SRV-DC01.
- **Host:** endereço IP ou hostname, sem protocolo ou caminho.
- **Porta TCP:** porta do serviço a monitorar, como 22 (SSH), 80 (HTTP), 443 (HTTPS) ou 3389 (RDP).
- **Tipo:** classe do equipamento.
- **Intervalo:** frequência em segundos, entre 5 e 3600.
- **Monitoramento:** habilita ou desabilita as verificações periódicas.

Quando uma conexão TCP é estabelecida, o status é **Online**. Caso contrário, é **Offline**. Offline não significa necessariamente que o equipamento inteiro esteja desligado: a porta pode estar fechada, filtrada por firewall ou inacessível a partir do servidor NetWatch.

## API REST

As respostas são JSON, exceto a exclusão bem-sucedida, que retorna 204 No Content.

| Método | Endpoint | Função |
|---|---|---|
| GET | /api/health | Estado da aplicação |
| GET | /api/summary | Contagem por status |
| GET | /api/devices | Lista dispositivos e histórico |
| POST | /api/devices | Cadastra um dispositivo |
| POST | /api/devices/{id}/check | Solicita verificação manual |
| DELETE | /api/devices/{id} | Exclui um dispositivo |

Exemplo de cadastro:

~~~bash
curl -X POST http://127.0.0.1:8080/api/devices \
  -H 'Content-Type: application/json' \
  -d '{"name":"Servidor Web","host":"192.168.10.10","port":443,"type":"servidor","intervalSeconds":30,"enabled":true}'
~~~

## Testes e limitações

Execute os testes com:

~~~bash
go test -race -cover ./...
go vet ./...
~~~

O monitoramento atual verifica abertura de conexão TCP com timeout de 2,5 segundos. Não coleta SNMP, CPU, memória, tráfego ou topologia LLDP/CDP; não executa ping ICMP, comandos SSH ou alertas externos. O armazenamento JSON é local e não foi projetado para múltiplas instâncias ou alta concorrência. Este projeto é um MVP de laboratório, não uma plataforma NOC pronta para produção.

## Próximas evoluções sugeridas

1. Autenticação, autorização por perfil, MFA e TLS.
2. PostgreSQL, migrações e trilha de auditoria.
3. Coletores SNMP para CPU, memória, interfaces e tráfego.
4. Descoberta de topologia LLDP/CDP, alertas e métricas históricas.
5. Integração SSH assistida, com aprovação e registro de comandos.
