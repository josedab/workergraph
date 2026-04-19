# frozen_string_literal: true

require_relative "lib/workergraph/version"

Gem::Specification.new do |spec|
  spec.name = "workergraph"
  spec.version = WorkerGraph::VERSION
  spec.authors = ["WorkerGraph"]
  spec.summary = "WorkerGraph Ruby SDK - Observability for distributed worker pools"
  spec.description = "Idiomatic Ruby client for the WorkerGraph observability platform with retry logic, pagination, and typed models."
  spec.homepage = "https://github.com/workergraph/workergraph"
  spec.license = "Apache-2.0"
  spec.required_ruby_version = ">= 3.0.0"
  spec.files = Dir["lib/**/*.rb"]
  spec.require_paths = ["lib"]
end
