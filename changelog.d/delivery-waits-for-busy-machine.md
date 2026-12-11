- **A delivery review no longer calls the folder unreadable while the machine is reading GitHub for something else**:
  when the machine answers that it is busy, the review waits for the other read and asks again, so **Accept delivery**
  is not held off by a session list refreshing a pull request at the same moment.
