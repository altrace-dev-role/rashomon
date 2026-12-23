package treesit

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// shown is a file's declarations, one to a line: kind, qualified name, the
// lines it spans, its parameters and, where it is counted, the arguments it
// admits.
func shown(f File) string {
	var b strings.Builder
	for _, d := range f.Decls {
		fmt.Fprintf(&b, "%s %s %d-%d", d.Kind, d.Qual, d.Line, d.End)
		if d.Sig != "" {
			b.WriteString(" " + d.Sig)
		}
		if d.Counted {
			fmt.Fprintf(&b, " %d..%d", d.Min, d.Max)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func imported(f File) string {
	var out []string
	for _, i := range f.Imports {
		s := i.Spec
		if len(i.Names) > 0 {
			s += "{" + strings.Join(i.Names, ",") + "}"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// TestScan_Declarations: AC-M6.2. Each language's reader names the
// declarations of a file with the lines they span, and what it imports;
// nothing inside a comment, a string or a body is one.
func TestScan_Declarations(t *testing.T) {
	for _, c := range []struct{ name, rel, src, decls, imports string }{
		{"typescript", "src/auth.ts", tsSource, tsDecls, "./db @acme/log ./types ./side ./lazy ./all"},
		{"javascript", "lib/a.js", jsSource, jsDecls, "./dep fs"},
		{"python", "app/h.py", pySource, pyDecls, "os app.db{Session,Base} .util{one} ..{pkg}"},
		{"rust", "src/a.rs", rsSource, rsDecls, "crate::db::Pool crate::db::Row super::util::* std::fmt self::inner"},
		{"java", "src/main/java/com/x/Foo.java", javaSource, javaDecls, "java.util.List com.x.db.Pool.open com.x.model.*"},
		{"php", "app/Http/C.php", phpSource, phpDecls, `App\Models\User App\Db\Pool App\Db\Row /helpers.php`},
		{"ruby", "lib/a.rb", rbSource, rbDecls, "json ./util"},
		{"cpp", "src/a.cpp", cppSource, cppDecls, "a.h <vector>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := Scan(c.rel, []byte(c.src))
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			if got := shown(f); got != c.decls {
				t.Errorf("declarations:\n%s\nwant:\n%s", got, c.decls)
			}
			if got := imported(f); got != c.imports {
				t.Errorf("imports %q, want %q", got, c.imports)
			}
		})
	}
}

const tsSource = `#!/usr/bin/env node
import { open } from './db';
import type { Logger } from "@acme/log";
export * from './types';
import './side';
// function commented() {}
/* class Commented {} */
const text = "function quoted() { }";
export const LIMIT: number = 10, other = { a: 1 };
export function load(id: string, opts?: { deep: boolean }, ...rest: Map<string, number>[]): { ok: boolean } {
  function local() {}
  const re = /[/{]"/g;
  return { ok: ` + "`${re.test(`a}`)}`" + ` };
}
export const save = async (x: number = 1, { y }: P) => {
  await import('./lazy');
};
export abstract class Store<T extends { id: string }> extends Base<T> implements A {
  private static cache = new Map<string, number>();
  constructor(private readonly db: Db, @Inject() log: Logger) { super(); }
  static async get(id: string): Promise<{ a: 1 } | null> { return null; }
  get size(): number { return 0; }
  handle = (e: Event) => { this.x(); };
  abstract close(): void;
  #secret(a) {}
}
export interface Row { id: string; load(): void }
export type Key = keyof Row;
enum Color { Red, Green }
namespace NS {
  export function inner() {}
}
export default function () {}
function over(a: string): void;
function over(a: string, b: number): void;
function over(a: any, b?: any) {}
let when = a ? 1 : 2
import all = require('./all')
`

const tsDecls = `const text 8-8
const LIMIT 9-9
const other 9-9
func load 10-14 (id, opts?, ...rest) 1..-1
func save 15-17 (x?, {}) 1..2
class Store 18-26
method Store.constructor 20-20 (db, log) 2..2
method Store.get 21-21 (id) 1..1
method Store.size 22-22
method Store.handle 23-23 (e) 1..1
method Store.close 24-24 () 0..0
method Store.#secret 25-25 (a) 1..1
type Row 27-27
type Key 28-28
type Color 29-29
type NS 30-32
func NS.inner 31-31 () 0..0
func default 33-33 () 0..0
func over 36-36 (a, b?) 1..2
var when 37-37
`

const jsSource = `'use strict'
const dep = require('./dep')
const { readFile } = require('fs')
exports.run = function (a, b) { return a / b / 2 }
module.exports.stop = () => 1
module.exports = { run }
class A { go(x) { if (x) { return <p>Don't {x}</p> } } }
`

const jsDecls = `const dep 2-2
func run 4-4 (a, b)
func stop 5-5 ()
class A 7-7
method A.go 7-7 (x)
`

const pySource = `"""def doc(): pass"""
import os
from app.db import (Session as S,
                    Base)
from .util import one
from .. import pkg
LIMIT = 10
lower = 1

@app.get("/x")
async def load(a, /, b: Dict[str, int] = {}, *args, key, **kw) -> Dict[str, int]:
    def local():
        pass
    return f"{a['k']}"

class Store(Base):
    KIND = 1

    def save(self, x=1, \
             y=2):
        return x

    @classmethod
    def make(cls): return cls()

if True:
    def late(): pass
`

const pyDecls = `const LIMIT 7-7
func load 11-14 (a, b?, *args, key, **kw) 2..-1
class Store 16-24
const Store.KIND 17-17
method Store.save 19-21 (x?, y?) 0..2
method Store.make 24-24 () 0..0
func late 27-27 () 0..0
`

const rsSource = `//! fn doc() {}
use crate::db::{Pool, Row as R};
use super::util::*;
use std::fmt;
mod inner;
/* outer /* nested */ fn hidden() {} */
#[derive(Debug)]
pub struct Point<'a> { x: &'a str, c: char }
pub enum Kind { A(u8), B { x: i32 } }
pub trait Shape { fn area(&self) -> f64; fn name(&self) -> String { "}".into() } }
impl<'a> Shape for Point<'a> where Self: Sized {
    fn area(&self) -> f64 { let q = '{'; let r = r#"}"}"#; 0.0 }
}
impl Point<'_> {
    pub const ZERO: i32 = 0;
    pub async fn new(x: &str, mut y: Vec<(i32, i32)>) -> Self { todo!() }
}
pub(crate) fn run<F: Fn(i32) -> i32>(f: F) where F: Copy {
    fn local() {}
}
const MAX: usize = 1;
static mut COUNT: u32 = 0;
type Alias = Vec<u8>;
mod tests { fn check() {} }
`

const rsDecls = `type Point 8-8
type Kind 9-9
type Shape 10-10
method Shape.area 10-10 () 0..0
method Shape.name 10-10 () 0..0
method Point.area 12-12 () 0..0
const Point.ZERO 15-15
method Point.new 16-16 (x, y) 2..2
func run 18-20 (f) 1..1
const MAX 21-21
var COUNT 22-22
type Alias 23-23
func tests.check 24-24 () 0..0
`

const javaSource = `package com.x;
import java.util.List;
import static com.x.db.Pool.open;
import com.x.model.*;
/** class Doc {} */
@RestController
@RequestMapping("/api")
public class Foo<T extends Comparable<T>> extends Base implements A, B {
    public static final int MAX = 10;
    private final List<String> names = List.of("a{");
    static { init(); }
    public Foo(int a) { this.a = a; }
    @GetMapping("/x") public <R> Map<String, List<R>> get(@PathVariable("id") final String id, int... ns) throws IOException { return null; }
    abstract void close();
    enum Color { RED(1), GREEN(2) { void odd() {} }; Color(int v) {} int v() { return 1; } }
    interface Inner { default int one() { return 1; } }
    record Pair(int a, int b) { }
}
@interface Marker { String value() default "x"; }
`

const javaDecls = `class Foo 8-18
const Foo.MAX 9-9
method Foo.Foo 12-12 (a) 1..1
method Foo.get 13-13 (id, ...ns) 1..-1
method Foo.close 14-14 () 0..0
type Foo.Color 15-15
method Foo.Color.Color 15-15 (v) 1..1
method Foo.Color.v 15-15 () 0..0
type Foo.Inner 16-16
method Foo.Inner.one 16-16 () 0..0
class Foo.Pair 17-17
type Marker 19-19
method Marker.value 19-19 () 0..0
`

const phpSource = `<p>function html() {}</p>
<?php
namespace App\Http;
use App\Models\User;
use App\Db\{Pool, Row as R};
require_once __DIR__ . '/helpers.php';
# function c() {}
#[Attribute]
const LIMIT = 5;
abstract class C extends Base implements I {
    use Loggable;
    public const MAX = 1;
    private ?string $name = "class {$x} {";
    public function __construct(private readonly Pool $pool, ?User &$u = null, string ...$rest) { $f = function ($q) {}; }
    abstract protected function close(): void;
    public static function &make(): static { return new static(C::class); }
}
interface I { public function a(); }
trait T { function b() {} }
enum Suit: string { case Hearts = 'H'; public function label(): string { return ''; } }
function helper(array $xs) { return <<<EOT
  } function heredoc() {
  EOT; }
?>
<b>it's } html</b>
`

const phpDecls = `const LIMIT 9-9
class C 10-17
const C.MAX 12-12
method C.__construct 14-14 (pool, u?, ...rest) 1..-1
method C.close 15-15 () 0..-1
method C.make 16-16 () 0..-1
type I 18-18
method I.a 18-18 () 0..-1
type T 19-19
method T.b 19-19 () 0..-1
type Suit 20-20
method Suit.label 20-20 () 0..-1
func helper 21-23 (xs) 1..-1
`

const rbSource = `require 'json'
require_relative 'util'
=begin
def hidden; end
=end
LIMIT = 10
module Billing
  class Invoice < Base
    RATE = 0.2
    attr_reader :total
    def initialize(a, b = 1, *rest, key:, opt: 2, **kw, &blk)
      @a = a if b
      while a do a -= 1 end
      x = if b then 1 else 2 end
      rest.each do |r| puts "#{r} end" end
      y = { if: 1, end: 2 }
    end
    def self.build
      sql = <<~SQL
        end end def not_here
      SQL
      %w[if do end]
    end
    def paid? = @paid
    class << self
      def shared(a) ; end
    end
  end
end
def top_level a, b
  a.class
end
`

const rbDecls = `const LIMIT 6-6
type Billing 7-29
class Billing.Invoice 8-28
const Billing.Invoice.RATE 9-9
method Billing.Invoice.initialize 11-17 (a, b?, *rest, key:, opt:?, **kw, &blk)
method Billing.Invoice.build 18-23 () 0..0
method Billing.Invoice.paid? 24-24 () 0..0
method Billing.Invoice.shared 26-26 (a) 1..1
func top_level 30-32 (a, b) 2..2
`

const cppSource = `#include "a.h"
#include <vector>
#define OPEN {
#if defined(WIN32)
void only_win() {
#else
void only_nix() {
#endif
}
namespace acme::net {
class Forward;
template <typename T, int N = 3>
class Socket final : public Base<T> {
 public:
  explicit Socket(int fd = -1) : fd_(fd), b_{1} { open(); }
  ~Socket();
  virtual void send(const std::string& s, std::map<int, int> m) const override;
  bool operator==(const Socket& o) const { return true; }
  static constexpr int kMax = 1'000;
 private:
  int fd_;
};
struct Pair { int a; int b; };
enum class Color : int { Red, Green };
using Handler = std::function<void(int)>;
typedef unsigned long Size;
const char* kName = R"x(} ")x";
int Socket::helper(int a, ...) { return a ? 1 : 2; }
static int count(void);
}
extern "C" { void c_api(int x); }
TEST(Suite, Name) { int y; }
int main(int argc, char** argv) { return 0; }
`

const cppDecls = `func only_win 5-9 () 0..0
class acme.net.Socket 13-22
method acme.net.Socket.Socket 15-15 (fd?) 0..1
method acme.net.Socket.~Socket 16-16 () 0..0
method acme.net.Socket.send 17-17 (s, m) 2..2
method acme.net.Socket.operator== 18-18 (o) 1..1
const acme.net.Socket.kMax 19-19
type acme.net.Pair 23-23
type acme.net.Color 24-24
type acme.net.Handler 25-25
type acme.net.Size 26-26
const acme.net.kName 27-27
method acme.net.Socket.helper 28-28 (a, ...) 1..-1
func acme.net.count 29-29 () 0..0
func c_api 31-31 (x) 1..1
func main 33-33 (argc, argv) 2..2
`

// TestScan_RefusesWhatDoesNotBalance: a file whose brackets or blocks do not
// pair is refused with the line and the reason, never read by halves.
func TestScan_RefusesWhatDoesNotBalance(t *testing.T) {
	for _, c := range []struct {
		rel, src string
		line     int
	}{
		{"a.ts", "function a() {\n  if (x) {\n}\n", 1},
		{"a.java", "class A { }\n}\n", 2},
		{"a.py", "x = (1,\n", 1},
		{"a.rb", "def a\n  if b\nend\n", 1},
		{"a.rb", "def a\nend\nend\n", 3},
	} {
		_, err := Scan(c.rel, []byte(c.src))
		var pe ParseError
		if !errors.As(err, &pe) || pe.Line != c.line || pe.Why == "" {
			t.Errorf("%s %q: %v, want a refusal at line %d", c.rel, c.src, err, c.line)
		}
	}
}

// TestScan_NeverPanics: every prefix of every fixture reads or is refused.
func TestScan_NeverPanics(t *testing.T) {
	for rel, src := range map[string]string{"a.ts": tsSource, "a.jsx": jsSource, "a.py": pySource, "a.rs": rsSource,
		"a.java": javaSource, "a.php": phpSource, "a.rb": rbSource, "a.cc": cppSource} {
		for i := 0; i <= len(src); i++ {
			if f, err := Scan(rel, []byte(src[:i])); err == nil && f.Lang == "" {
				t.Fatalf("%s: a prefix of %d bytes read as no language", rel, i)
			}
		}
	}
}
