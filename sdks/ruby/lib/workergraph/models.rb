# frozen_string_literal: true

module WorkerGraph
  Queue = Struct.new(:id, :name, :status, :risk_score, :backlog_depth, :retry_rate, :technology, :environment, keyword_init: true)
  Incident = Struct.new(:id, :inc_type, :severity, :status, :queue_ids, :fingerprint, :cluster_id, keyword_init: true)
  SLO = Struct.new(:id, :name, :queue_id, :metric, :target, :window, keyword_init: true)
  Deployment = Struct.new(:id, :service, :sha, :environment, :deployed_at, :source, keyword_init: true)

  class PaginatedResponse
    include Enumerable

    attr_reader :data, :meta

    def initialize(data, meta = {})
      @data = data
      @meta = meta
    end

    def each(&block)
      @data.each(&block)
    end

    def size
      @data.size
    end
  end
end
