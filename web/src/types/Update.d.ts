interface UpdateAvailableResponse {
  id: number;
  name: string;
}

export interface UpdateStatus {
  checked_at: string | null;
}

export interface GithubRelease {
  id:               number;
  node_id:          string;
  url:              string;
  html_url:         string;
  tag_name:         string;
  target_commitish: string;
  name:             string;
  body:             string;
  created_at:       string;
  published_at:     string;
  author:           GithubAuthor;
  assets:           GitHubReleaseAsset[];
}

export interface GitHubReleaseAsset {
  url:                  string;
  id:                   number;
  node_id:              string;
  name:                 string;
  label:                string;
  uploader:             GithubAuthor;
  content_type:         string;
  state:                string;
  size:                 number;
  download_count:       number;
  created_at:           string;
  updated_at:           string;
  browser_download_url: string;
}

export interface GithubAuthor {
  login:       string;
  id:          number;
  node_id:     string;
  avatar_url:  string;
  gravatar_id: string;
  url:         string;
  html_url:    string;
  type:        string;
}
