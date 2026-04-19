# frozen_string_literal: true

require_relative "workergraph/version"
require_relative "workergraph/client"
require_relative "workergraph/models"

module WorkerGraph
  class Error < StandardError; end
  class APIError < Error
    attr_reader :status_code

    def initialize(message, status_code: 0)
      super(message)
      @status_code = status_code
    end
  end
end
