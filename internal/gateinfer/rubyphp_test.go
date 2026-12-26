package gateinfer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/shape"
)

const (
	gemfile   = "source 'https://rubygems.org'\n"
	testTask  = "require 'rake/testtask'\n\nRake::TestTask.new do |t|\n  t.pattern = 'test/**/*_test.rb'\nend\n"
	railsRake = "require_relative \"config/application\"\n\nRails.application.load_tasks\n"
)

// TestRubyPHP_EachProjectItsOwnTestCommand: each Ruby and PHP project names
// the command its own files declare, and each decoy, the same files less the
// one that declares a test, names none. Every command named is one the
// recorder reads as a test run: a gate in words no runner row reads would
// stay owed after the tests had passed.
func TestRubyPHP_EachProjectItsOwnTestCommand(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		argv  string // "" for none
		from  string
	}{
		{"Gemfile, Rakefile and test/", map[string]string{"Gemfile": gemfile, "Rakefile": testTask, "test/": ""}, "rake test", "Rakefile"},
		{"a Rakefile alone, by TestTask", map[string]string{"Rakefile": testTask, "test/": ""}, "rake test", "Rakefile"},
		{"a Rakefile alone, by task", map[string]string{"Rakefile": "task :test do\n  ruby 'test/all.rb'\nend\n", "test/": ""}, "rake test", "Rakefile"},
		{"Rails", map[string]string{"Gemfile": gemfile, "bin/rails": "#!/usr/bin/env ruby\n", "Rakefile": railsRake, "test/": ""}, "rake test", "Rakefile"},
		{"spec/ over a Rakefile", map[string]string{"Gemfile": gemfile, "Rakefile": testTask, "test/": "", "spec/": ""}, "bundle exec rspec", "Gemfile"},
		{"another manifest over a Rakefile", map[string]string{"Package.swift": "\n", "Rakefile": testTask, "test/": ""}, "swift test", "Package.swift"},
		{"decoy: a Rakefile that declares no test", map[string]string{"Gemfile": gemfile, "Rakefile": "require 'bundler/gem_tasks'\n", "test/": ""}, "", ""},
		{"decoy: a Rakefile with no test/", map[string]string{"Rakefile": testTask}, "", ""},
		{"decoy: test is a file", map[string]string{"Rakefile": testTask, "test": "\n"}, "", ""},
		{"decoy: Gemfile and test/ with no Rakefile", map[string]string{"Gemfile": gemfile, "test/": ""}, "", ""},

		{"composer script, a list", map[string]string{"composer.json": `{"scripts":{"test":["@php artisan config:clear","@php artisan test"]}}`}, "composer test", "composer.json"},
		{"composer script, a list of one", map[string]string{"composer.json": `{"scripts":{"test":["phpunit"]}}`}, "composer test", "composer.json"},
		{"composer script over artisan", map[string]string{"composer.json": `{"scripts":{"test":["phpunit"]}}`, "artisan": "#!/usr/bin/env php\n", "tests/": ""}, "composer test", "composer.json"},
		{"decoy: an empty list", map[string]string{"composer.json": `{"scripts":{"test":[]}}`}, "", ""},
		{"decoy: a list of blanks", map[string]string{"composer.json": `{"scripts":{"test":[" "]}}`}, "", ""},
		{"decoy: a list that holds no command", map[string]string{"composer.json": `{"scripts":{"test":["phpunit",1]}}`}, "", ""},
		{"decoy: a script that is an object", map[string]string{"composer.json": `{"scripts":{"test":{"a":"phpunit"}}}`}, "", ""},
		{"Laravel", map[string]string{"composer.json": `{"name":"a/b"}`, "artisan": "#!/usr/bin/env php\n", "tests/": "", "phpunit.xml": "<phpunit/>\n"}, "php artisan test", "artisan"},
		{"Laravel with Pest", map[string]string{"composer.json": `{"name":"a/b"}`, "artisan": "#!/usr/bin/env php\n", "tests/Pest.php": "<?php\n"}, "vendor/bin/pest", "tests/Pest.php"},
		{"decoy: artisan with no tests/", map[string]string{"composer.json": `{"name":"a/b"}`, "artisan": "#!/usr/bin/env php\n"}, "", ""},
		{"decoy: artisan with no composer.json", map[string]string{"artisan": "#!/usr/bin/env php\n", "tests/": ""}, "", ""},
		{"phpunit.xml alone", map[string]string{"phpunit.xml": "<phpunit/>\n", "tests/": ""}, "phpunit", "phpunit.xml"},
		{"phpunit.xml.dist alone", map[string]string{"phpunit.xml.dist": "<phpunit/>\n", "tests/": ""}, "phpunit", "phpunit.xml.dist"},
		{"phpunit.xml and the project's program", map[string]string{"phpunit.xml": "<phpunit/>\n", "tests/": "", "vendor/bin/phpunit": "#!/usr/bin/env php\n"}, "vendor/bin/phpunit", "phpunit.xml"},
		{"decoy: phpunit.xml with no tests/", map[string]string{"phpunit.xml": "<phpunit/>\n"}, "", ""},
		{"decoy: phpunit.xml in a Pest project", map[string]string{"phpunit.xml": "<phpunit/>\n", "tests/Pest.php": "<?php\n"}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Infer(project(t, tc.files))
			if tc.argv == "" {
				if ok {
					t.Errorf("Infer = %q from %s, want none", got.Argv, got.From)
				}
				return
			}
			if !ok || strings.Join(got.Argv, " ") != tc.argv || got.From != tc.from {
				t.Fatalf("Infer = %q from %q (ok %v), want %q from %q", got.Argv, got.From, ok, tc.argv, tc.from)
			}
			in, err := json.Marshal(map[string]string{"command": tc.argv})
			if err != nil {
				t.Fatal(err)
			}
			if s := shape.Derive("Bash", in, []byte("key")); s.VerbClass != shape.VerbTest {
				t.Errorf("%q is recorded as %q, so no run of it clears its gate", tc.argv, s.VerbClass)
			}
		})
	}
}

// TestRubyPHP_ARakefileLineThatDeclaresTest: the spellings of the task test,
// and the near ones that leave `rake test` with nothing to run.
func TestRubyPHP_ARakefileLineThatDeclaresTest(t *testing.T) {
	for line, want := range map[string]bool{
		"task :test":                           true,
		"task(:test) do":                       true,
		"task :test => :build":                 true,
		"task test: :build do":                 true,
		"task 'test' do":                       true,
		`task "test" do`:                       true,
		"Rake::TestTask.new":                   true,
		"  Rake::TestTask.new(:test) do |t|":   true,
		"Rake::TestTask.new { |t| t.verbose }": true,
		"Minitest::TestTask.create":            true,
		"Minitest::TestTask.create(:test) do":  true,
		"Rails.application.load_tasks":         true,
		"task :tests do":                       false,
		"task :test_unit do":                   false,
		"task default: :test":                  false,
		"  task :test do":                      false,
		"tasks :test":                          false,
		"Rake::TestTask.new(:units) do |t|":    false,
		"# Rake::TestTask.new":                 false,
		"require 'rake/testtask'":              false,
	} {
		if got := declaresTest(line); got != want {
			t.Errorf("declaresTest(%q) = %v, want %v", line, got, want)
		}
	}
}
