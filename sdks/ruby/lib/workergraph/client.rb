# frozen_string_literal: true

require "net/http"
require "json"
require "uri"

module WorkerGraph
  class Config
    attr_accessor :server_url, :api_key, :workspace_id, :timeout, :max_retries, :retry_delay

    def initialize(server_url:, api_key: "", workspace_id: "", timeout: 10, max_retries: 3, retry_delay: 1.0)
      @server_url = server_url.chomp("/")
      @api_key = api_key
      @workspace_id = workspace_id
      @timeout = timeout
      @max_retries = max_retries
      @retry_delay = retry_delay
    end
  end

  class Client
    VERSION = "1.0.0"

    def initialize(config)
      raise ArgumentError, "server_url is required" if config.server_url.nil? || config.server_url.empty?

      @config = config
    end

    def list_queues(status: nil, limit: nil, offset: nil)
      params = {}
      params[:status] = status if status
      params[:limit] = limit if limit
      params[:offset] = offset if offset
      data = get("/v1/queues", params)
      queues = (data["data"] || []).map { |q| Queue.new(**q.transform_keys(&:to_sym)) }
      PaginatedResponse.new(queues)
    end

    def get_queue(queue_id)
      data = get("/v1/queues/#{queue_id}")
      Queue.new(**data["data"].transform_keys(&:to_sym))
    end

    def list_incidents(status: nil, severity: nil, limit: nil)
      params = {}
      params[:status] = status if status
      params[:severity] = severity if severity
      params[:limit] = limit if limit
      data = get("/v1/incidents", params)
      incidents = (data["data"] || []).map { |i| Incident.new(**i.transform_keys(&:to_sym)) }
      PaginatedResponse.new(incidents)
    end

    def list_incident_clusters
      data = get("/v1/incidents/clusters")
      PaginatedResponse.new(data["data"] || [])
    end

    def create_deployment(service:, sha:, environment: "", source: "ruby-sdk")
      post("/v1/deployments", {
        service: service, sha: sha, environment: environment,
        source: source, workspace_id: @config.workspace_id
      })
    end

    def list_slos
      data = get("/v1/slos")
      PaginatedResponse.new(data["data"] || [])
    end

    def create_slo(name:, queue_id:, metric:, target:, window: "7d")
      post("/v1/slos", { name: name, queue_id: queue_id, metric: metric, target: target, window: window })
    end

    def health
      get("/health")
    end

    def emit_event(type:, queue_id: nil, job_id: nil, worker_id: nil, status: nil, metadata: {}, occurred_at: nil)
      payload = { type: type, occurred_at: occurred_at || Time.now.utc.iso8601 }
      payload[:queue_id] = queue_id if queue_id
      payload[:job_id] = job_id if job_id
      payload[:worker_id] = worker_id if worker_id
      payload[:status] = status if status
      payload[:metadata] = metadata unless metadata.empty?
      payload[:workspace_id] = @config.workspace_id unless @config.workspace_id.empty?
      post("/v1/events", payload)
    rescue StandardError
      nil
    end

    def list_workers(status: nil, pool_id: nil, limit: nil)
      params = {}
      params[:status] = status if status
      params[:pool_id] = pool_id if pool_id
      params[:limit] = limit if limit
      data = get("/v1/workers", params)
      PaginatedResponse.new(data["data"] || [])
    end

    def list_jobs(queue_id: nil, status: nil, limit: nil)
      params = {}
      params[:queue_id] = queue_id if queue_id
      params[:status] = status if status
      params[:limit] = limit if limit
      data = get("/v1/jobs", params)
      PaginatedResponse.new(data["data"] || [])
    end

    def list_deployments
      data = get("/v1/deployments")
      PaginatedResponse.new(data["data"] || [])
    end

    def get_incident(incident_id)
      data = get("/v1/incidents/#{incident_id}")
      Incident.new(**data["data"].transform_keys(&:to_sym))
    end

    private

    def get(path, params = {})
      uri = URI("#{@config.server_url}#{path}")
      uri.query = URI.encode_www_form(params) unless params.empty?
      request(Net::HTTP::Get.new(uri))
    end

    def post(path, body)
      uri = URI("#{@config.server_url}#{path}")
      req = Net::HTTP::Post.new(uri)
      req.body = JSON.generate(body)
      request(req)
    end

    def request(req)
      req["Content-Type"] = "application/json"
      req["User-Agent"] = "workergraph-sdk-ruby/#{VERSION}"
      req["Authorization"] = "Bearer #{@config.api_key}" unless @config.api_key.empty?
      req["X-Workspace-ID"] = @config.workspace_id unless @config.workspace_id.empty?

      last_error = nil
      @config.max_retries.times do |attempt|
        begin
          uri = URI(req.uri.to_s)
          http = Net::HTTP.new(uri.host, uri.port)
          http.use_ssl = uri.scheme == "https"
          http.open_timeout = @config.timeout
          http.read_timeout = @config.timeout
          response = http.request(req)

          raise APIError.new("HTTP #{response.code}", status_code: response.code.to_i) if response.code.to_i >= 400 && response.code.to_i < 500
          raise "HTTP #{response.code}" if response.code.to_i >= 500

          return JSON.parse(response.body)
        rescue APIError
          raise
        rescue StandardError => e
          last_error = e
        end
        sleep(@config.retry_delay * (2**attempt)) if attempt < @config.max_retries - 1
      end
      raise APIError, "request failed after #{@config.max_retries} retries: #{last_error&.message}"
    end
  end
end
