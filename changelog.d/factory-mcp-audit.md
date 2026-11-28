- **The Factory over MCP is safer to retry, and can be finished there**: a merge approval no longer outlives a merge
  that failed to start or that you stopped, so **Try again** brings the pipeline back to **Ready to merge**. For a
  connected AI client, `reet_start_outcome` now needs a `request_id` and `reet_send_pipeline_back` needs
  `seen_updated_at`, so a call sent twice acts once; moving on from one part of a split stage names the part; and an
  agent whose pipeline waits at Ready to merge or in delivery review is no longer told anything by a bearer-token or
  OAuth connection. Two new tools, `reet_answer_pipeline_agent` and `reet_decide_delivery`, let a client answer a stage
  agent's approval or question and accept a delivery or send it back. Both are off for every connection until you turn
  on **May answer stage agents and decide deliveries** under **Account → MCP access**. `reet_list_factory` is quicker
  and can be filtered by outcome or state.
