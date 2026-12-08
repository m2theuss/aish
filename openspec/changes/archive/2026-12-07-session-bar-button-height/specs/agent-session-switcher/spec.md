# Spec Delta

## ADDED Requirements

### Requirement: Session bar buttons share the same height
Na barra da sessão, o botão do seletor (`Agentes: N`) e o botão de modo (`Modo leitura` ou `Modo edição`) SHALL ter a mesma altura em pixels e o mesmo centro vertical, em qualquer zoom e com qualquer um dos dois modos. A mudança SHALL alterar apenas altura e alinhamento vertical: cor, texto, largura, indicador de estado e comportamento dos botões SHALL permanecer.

#### Scenario: Seletor ao lado do modo leitura
- **WHEN** a barra mostra `Agentes: 1` e `Modo leitura`
- **THEN** os dois botões têm a mesma altura e o mesmo centro vertical

#### Scenario: Seletor ao lado do modo edição
- **WHEN** o usuário alterna para `Modo edição` com `Agentes: 3` visível
- **THEN** os dois botões continuam com a mesma altura e o mesmo centro vertical

#### Scenario: Comportamento inalterado
- **WHEN** o usuário clica em cada botão
- **THEN** o seletor abre ou fecha a lista e o botão de modo alterna o modo, como antes
