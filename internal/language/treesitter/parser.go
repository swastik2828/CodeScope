// this file provides a thread safe resource bounded wrapper around the native tree sitter bindings. It manages parser lifecycles and enforces per-file execution timeouts to prevent AST bomb attacks or resource exhaustion

package treesitter

