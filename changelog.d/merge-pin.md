- **Only the commit you accepted is merged**: a commit pushed after you approved a merge could be merged without your review.
  The merge agent is now told the exact commit you accepted and to have GitHub refuse any other, and reet checks afterwards:
  if the pull request is at another commit, or was merged at one, the delivery comes back to you and says so.
