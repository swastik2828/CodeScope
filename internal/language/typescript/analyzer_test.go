package typescript

import (
	"context"
	"testing"

	"github.com/swastik2828/CodeScope/internal/ir"
)

func TestTSAnalyzerValidSource(t *testing.T) {
	src := `import type { Config } from './config';
import { logger } from './logger';

export interface User {
  id: string;
  name: string;
}

export type UserID = string | number;

export enum Role {
  Admin = 'admin',
  Guest = 'guest',
}

export namespace Domain {
  export const DEFAULT_ROLE = Role.Guest;
}

export class UserService {
  private cache: Map<string, User> = new Map();

  public async findById(id: UserID): Promise<User | undefined> {
    if (!id || id === '') {
      return undefined;
    }
    logger.info(id);
    return this.cache.get(String(id));
  }

  protected reset(): void {
    this.cache.clear();
  }
}

export const formatUser = (u: User): string => u.name;
`
	a := NewTSAnalyzer()
	ctx := context.Background()

	unit, err := a.Parse(ctx, []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	unit.Path = "src/user.service.ts"

	file, err := a.Extract(ctx, unit)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	if file.Language != "typescript" {
		t.Fatalf("Language = %q; want typescript", file.Language)
	}
	if len(file.Imports) != 2 {
		t.Errorf("got %d imports; want 2 (%+v)", len(file.Imports), file.Imports)
	}

	got := map[string]ir.Symbol{}
	for _, s := range file.Symbols {
		got[s.Name] = s
	}

	want := map[string]ir.SymbolKind{
		"User":         ir.KindInterface,
		"UserID":       ir.KindTypeAlias,
		"Role":         ir.KindEnum,
		"Domain":       ir.KindNamespace,
		"DEFAULT_ROLE": ir.KindConstant,
		"UserService":  ir.KindClass,
		"findById":     ir.KindMethod,
		"reset":        ir.KindMethod,
		"formatUser":   ir.KindFunction,
	}

	for name, kind := range want {
		sym, ok := got[name]
		if !ok {
			t.Errorf("missing symbol %q (got: %+v)", name, file.Symbols)
			continue
		}
		if sym.Kind != kind {
			t.Errorf("symbol %q kind = %s; want %s", name, sym.Kind, kind)
		}
	}

	if got["findById"].Visibility != ir.VisibilityPublic || got["findById"].Parent != "UserService" {
		t.Errorf("unexpected findById metadata: %+v", got["findById"])
	}
	if got["reset"].Visibility != ir.VisibilityProtected {
		t.Errorf("expected reset protected, got %+v", got["reset"])
	}
	if got["DEFAULT_ROLE"].Parent != "Domain" {
		t.Errorf("expected DEFAULT_ROLE parent Domain, got %+v", got["DEFAULT_ROLE"])
	}
}

func TestTSAnalyzerInvalidAndCancelled(t *testing.T) {
	a := NewTSAnalyzer()
	if _, err := a.Parse(context.Background(), []byte("interface Broken { id: string")); err == nil {
		t.Fatal("expected error for unclosed interface")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Parse(ctx, []byte("export type X = string;")); err == nil {
		t.Fatal("expected context cancellation error")
	}
}
