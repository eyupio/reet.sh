- **A machine's limit of 32 live sessions counts chats too**: a new terminal or a new chat is refused when the
  terminals and chats already running on a machine total 32, so the controller can always list every one of them.
  Before, chats were not counted and nothing limited them. A machine already past 32 keeps everything it runs; only
  new starts are refused. The refusal now reads "That machine is at its limit of live terminals and chats. End one and
  try again." for both kinds, where it used to read as a start the machine had failed.
