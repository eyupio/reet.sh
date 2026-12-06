- **Old server reports clear themselves**: empty `reet-server` reports, such as the ones a container restart leaves
  behind, are now removed after a day by default. Setting 0 in Admin keeps them, and another number changes the wait.
  An instance whose Admin settings were saved before this change has 0 stored, so it keeps its reports until an
  administrator sets a number of days.
