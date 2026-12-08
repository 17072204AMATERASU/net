# Code review — NetWatch Go

## Escopo

Revisão estática e testes locais do MVP NetWatch Go, escrito em Go, HTML, CSS e JavaScript. O aplicativo monitora a disponibilidade de uma porta TCP configurada para cada dispositivo.

## Correções aplicadas

- A verificação manual foi ajustada para funcionar mesmo quando o monitoramento periódico está desativado.
- Verificações concorrentes do mesmo dispositivo retornam conflito, em vez de iniciar operações simultâneas.
- A validação de host aceita endereços IPv4/IPv6 e hostnames válidos e rejeita protocolos, caminhos e labels DNS malformados.
- A decodificação JSON rejeita campos desconhecidos e conteúdo adicional após o objeto.
- Os identificadores são gerados com bytes aleatórios criptograficamente seguros.
- Cadastro e exclusão restauram o estado em memória quando a persistência falha.
- Listagem e persistência passaram a usar ordenação estável.
- O histórico é limitado aos 20 resultados mais recentes por dispositivo.
- Foram adicionados cabeçalhos HTTP de segurança e limites básicos de timeout no servidor.

## Verificações executadas

As verificações realizadas no ambiente local foram:

- go test -race -cover ./... — aprovado; cobertura observada de 46,4%.
- go vet ./... — aprovado.
- go build — aprovado.
- ode --check static/app.js — aprovado.
- Testes integrados HTTP locais — health check, recursos estáticos, validação de host, cadastro, verificação manual de dispositivo desativado e exclusão responderam conforme esperado.

Esses resultados demonstram que os fluxos testados funcionaram no ambiente de validação. Não representam garantia de ausência total de defeitos nem substituem testes no ambiente de rede onde o sistema será utilizado.

## Limitações importantes

- O monitoramento atual é de conexão TCP por porta; não implementa ping ICMP.
- Não há coleta SNMP de CPU, memória, interfaces ou tráfego.
- Não há descoberta LLDP/CDP nem mapa de topologia.
- Não há autenticação, autorização por perfis, MFA ou TLS.
- Os dados são persistidos em JSON local; não há PostgreSQL nem estratégia para múltiplas instâncias.
- Não há alertas externos, execução SSH ou automação de configuração de equipamentos.
- Os testes foram executados localmente, não em uma infraestrutura corporativa de produção.

## Conclusão

O projeto compila e os testes implementados passam no ambiente local. O NetWatch Go está adequado como MVP didático de monitoramento TCP. Ainda não deve ser considerado uma plataforma NOC pronta para produção. Antes de uma implantação real, devem ser priorizados autenticação e autorização, TLS, persistência robusta, auditoria, SNMP, métricas históricas, alertas e testes de integração em uma rede controlada.
