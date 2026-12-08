# ui-visual-consistency Specification

## Purpose

Padroniza a identidade visual do aish entre Windows e Linux: logo, cobertura de glifos e alinhamento dos elementos da aba.

## Requirements

### Requirement: Logo visible on Windows and Linux
A logo do aish SHALL aparecer na barra superior da interface nas duas plataformas, e a janela SHALL declarar o identificador de aplicativo `aish` para que ambientes Linux associem o ícone do `.desktop`.

#### Scenario: Linux
- **WHEN** o aish abre no Linux
- **THEN** a logo é exibida na barra superior

### Requirement: Unicode symbol and box-drawing fallback
A interface e o terminal SHALL renderizar setas, `>`, símbolos geométricos e caracteres de desenho de caixa usando fontes de fallback quando a fonte principal não os tem, nas duas plataformas, sem alterar a aparência do texto comum. Glifos ausentes em todas as fontes SHALL aparecer como um marcador discreto e não deslocar a grade do terminal.

#### Scenario: Desenho de caixa no terminal
- **WHEN** o terminal recebe `┌──┐│└──┘`
- **THEN** os caracteres aparecem como linhas, não como quadrados

#### Scenario: Texto comum
- **WHEN** o texto contém apenas letras, números e pontuação ASCII
- **THEN** a renderização é idêntica à anterior

### Requirement: Centered tab title
Na aba, o quadrado de cor, o nome do servidor e o sufixo de estado (por exemplo `· @claude`) SHALL ficar centralizados verticalmente entre si e em relação à altura da aba, e o conjunto SHALL ficar centralizado horizontalmente entre as bordas, sem sobrepor o indicador inferior da aba ativa.

#### Scenario: Aba ativa
- **WHEN** uma aba ativa mostra "Servidor · @claude"
- **THEN** o centro vertical do texto coincide com o do quadrado de cor, com a mesma folga acima e abaixo
