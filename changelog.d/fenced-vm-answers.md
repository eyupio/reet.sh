- **Sign-ins stay hidden in a site's answer to a fenced microVM**: a real sign-in that a site sent back in a header, such
  as the address of a redirect, could be read in the microVM when the site had escaped it or put it in base64. It is now
  put back to its stand-in in those forms too, and a `TRACE` request that carries a sign-in is refused. Update reet on the
  machines that run fenced microVMs.
