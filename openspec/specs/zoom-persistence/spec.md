# zoom-persistence Specification

## Purpose

Define como o aish salva o nível de zoom no arquivo de configuração e o restaura ao abrir, com valor padrão seguro quando o arquivo ou o valor não servem.

## Requirements

### Requirement: Zoom level is saved
Quando o nível de zoom muda (menu, atalhos ou roda), o aish SHALL salvar o valor inteiro, em percentual, no campo `zoom` do `settings.json` da pasta de configuração, com permissão restrita ao usuário e gravação atômica. O arquivo SHALL conter apenas preferências, sem segredos. A gravação SHALL ocorrer fora do desenho da interface e SHALL ser agrupada para não escrever a cada passo de uma sequência rápida de mudanças.

#### Scenario: Salvar após mudar
- **WHEN** o usuário muda o zoom para 160%
- **THEN** o `settings.json` passa a ter `"zoom": 160`

#### Scenario: Idioma preservado
- **WHEN** o usuário troca o idioma depois de mudar o zoom, ou o zoom depois do idioma
- **THEN** o `settings.json` mantém os dois campos

### Requirement: Zoom level is restored on start
Ao abrir, o aish SHALL ler o `zoom` do `settings.json` e aplicá-lo antes do primeiro desenho. Arquivo ausente, ilegível, sem o campo, ou valor que não seja um inteiro entre 60 e 250 SHALL resultar em 100%, sem erro visível e sem apagar os outros campos do arquivo.

#### Scenario: Restaurar
- **WHEN** o `settings.json` tem `"zoom": 160` e o app abre
- **THEN** o zoom inicial é 160% e a barra mostra `160%`

#### Scenario: Arquivo ausente
- **WHEN** não existe `settings.json`
- **THEN** o zoom inicial é 100%

#### Scenario: Valor inválido
- **WHEN** o campo `zoom` é 500, 10, `"abc"`, negativo ou decimal
- **THEN** o zoom inicial é 100% e o idioma salvo continua sendo lido

#### Scenario: Arquivo corrompido
- **WHEN** o `settings.json` não é um JSON válido
- **THEN** o zoom inicial é 100% e o app abre normalmente
