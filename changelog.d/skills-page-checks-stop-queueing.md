- **The Skills page no longer holds up other work while it checks published skills**: the check that a skill's public
  page still follows it loaded and hashed the whole skill inside a write transaction, once per published skill, so every
  other request waited. It now reads on its own connection.
