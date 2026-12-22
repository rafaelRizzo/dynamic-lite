# Mensagens do WhatsApp e do Discord via notificações do macOS

Nenhum dos dois tem API pública para ler as mensagens do próprio usuário (a do WhatsApp é só para empresas; bot do Discord não vê DMs). O caminho que sobra é ler as notificações que o macOS já mostra.

- **Fonte**: o banco SQLite do Centro de Notificações (`~/Library/Group Containers/group.com.apple.usernoted/db2/db`, ou `$DARWIN_USER_DIR/com.apple.notificationcenter/db2/db` em versões antigas), aberto só para leitura. Cada linha de `record` traz um plist binário com título, subtítulo e texto.
- **Permissão**: Acesso Total ao Disco. Não existe API para pedir: o app detecta a negativa e leva o usuário ao painel certo. Fica desligado por padrão.
- **Quando consulta**: a cada 1 s olha só data e tamanho do banco e do arquivo de log (WAL); consulta quando mudou. Na primeira leitura só anota o último id, para não repetir o que já chegou.
- **Só dois apps** (`net.whatsapp.WhatsApp`, `com.hnc.Discord`): o app não vira ponte de qualquer notificação.
- **Privacidade**: o texto vai do banco para a tela e para mais nada. Não é gravado nem entra em log. Ajuste "Esconder o texto" mostra só "Nova mensagem".
- **Rajadas**: mensagens seguidas do mesmo app viram um aviso só, com o último texto e a contagem. Sem som: o próprio app já toca o dele.
- **Limites**: só vê o que o app manda como notificação; não responde pela Island. Não foi conferido se o macOS grava no banco as notificações silenciadas pelo Foco: se gravar, a Island avisa mesmo com o Foco ligado. O formato do banco é interno da Apple e pode mudar: sem permissão o ajuste mostra "falta liberar o acesso"; com permissão e leitura falhando, mostra que o formato não é reconhecido.
