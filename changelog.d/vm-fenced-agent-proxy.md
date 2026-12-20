- **Sessions in fenced reet microVMs connect**: a fenced VM's reet now restarts itself with the fence's proxy settings
  when it starts without them, so it reaches the controller instead of ending "started on … and did not connect". A
  start refused because VMs were just turned off on the machine now says how to start on the machine itself and that
  nothing was started.
