// Poll the API cluster status
async function pollClusterStatus() {
    try {
        const response = await fetch('/api/health');
        if (!response.ok) {
            throw new Error(`HTTP error! status: ${response.status}`);
        }
        const cluster = await response.json();
        cluster.sort((a, b) => a.node_id - b.node_id);
        updateDashboard(cluster);
    } catch (error) {
        console.error("Failed to fetch cluster health:", error);
        showClusterOffline();
    }
}

// Poll recent URL shortener records and click analytics
async function pollRecentURLs() {
    try {
        const response = await fetch('/api/urls');
        if (!response.ok) {
            throw new Error(`HTTP error! status: ${response.status}`);
        }
        const urls = await response.json();
        updateRecentURLs(urls);
    } catch (error) {
        console.error("Failed to fetch recent URLs:", error);
    }
}

// Render dynamic elements for active nodes in the monitor grid
function updateDashboard(cluster) {
    const grid = document.getElementById('nodes-grid');
    grid.innerHTML = '';

    cluster.forEach(node => {
        const isOnline = node.status === 'Healthy';
        const card = document.createElement('div');
        card.className = 'node-card';
        
        const isLeader = node.role === 'Leader';
        const roleClass = isLeader ? 'leader' : 'follower';
        const roleText = node.role || 'Follower';

        card.innerHTML = `
            <div class="node-info-left">
                <div class="status-dot ${isOnline ? 'healthy' : 'offline'}"></div>
                <div class="node-details">
                    <h3>Node ${node.node_id} <span class="role-badge ${roleClass}">${roleText}</span></h3>
                    <span class="node-addr">${node.address}</span>
                </div>
            </div>
            <span class="node-status-text ${isOnline ? 'healthy' : ''}">${isOnline ? 'ONLINE' : 'OFFLINE'}</span>
        `;
        grid.appendChild(card);
    });
}

// Render the list of recent shortened links and click analytics
function updateRecentURLs(urls) {
    const tbody = document.getElementById('analytics-tbody');
    if (!urls || urls.length === 0) {
        tbody.innerHTML = `
            <tr>
                <td colspan="4" style="text-align: center; color: var(--text-muted); padding: 2rem;">
                    No shortened links recorded yet
                </td>
            </tr>
        `;
        return;
    }

    tbody.innerHTML = '';
    urls.forEach(item => {
        const tr = document.createElement('tr');
        const hostUrl = window.location.protocol + '//' + window.location.host + '/' + item.short_id;
        const formattedDate = new Date(item.created_at).toLocaleString();
        
        const clicks = item.clicks || 0;
        const clicksClass = clicks === 0 ? 'clicks-badge zero' : 'clicks-badge';

        tr.innerHTML = `
            <td>
                <a href="${hostUrl}" class="table-short-link" target="_blank">${item.short_id}</a>
            </td>
            <td style="max-width: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">
                <span title="${item.original_url}">${item.original_url}</span>
            </td>
            <td style="color: var(--text-muted); font-size: 0.85rem;">
                ${formattedDate}
            </td>
            <td style="text-align: center;">
                <span class="${clicksClass}">${clicks}</span>
            </td>
        `;
        tbody.appendChild(tr);
    });
}

// Display error card when cluster endpoint is offline/unreachable
function showClusterOffline() {
    const grid = document.getElementById('nodes-grid');
    grid.innerHTML = `
        <div class="node-card" style="border-color: rgba(239, 68, 68, 0.3);">
            <div class="node-info-left">
                <div class="status-dot offline"></div>
                <div class="node-details">
                    <h3 style="color: var(--status-red);">Cluster API Unreachable</h3>
                    <span class="node-addr">Connection refused or load balancer offline</span>
                </div>
            </div>
            <span class="node-status-text">OFFLINE</span>
        </div>
    `;
}

// Handle URL Shortening form submission
async function shortenURL(event) {
    event.preventDefault();
    const input = document.getElementById('long-url');
    const submitBtn = document.getElementById('submit-btn');
    const resultCard = document.getElementById('result-card');
    const resultLink = document.getElementById('result-link');
    
    const longUrl = input.value;
    if (!longUrl) return;

    submitBtn.disabled = true;
    submitBtn.textContent = 'Generating...';

    try {
        const response = await fetch('/api/shorten', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json'
            },
            body: JSON.stringify({ url: longUrl })
        });

        if (!response.ok) {
            throw new Error(`Server returned code ${response.status}`);
        }

        const data = await response.json();
        const hostUrl = window.location.protocol + '//' + window.location.host + data.short_url;
        resultLink.href = hostUrl;
        resultLink.textContent = hostUrl;
        resultCard.style.display = 'flex';
        
        input.value = '';
        
        // Instant refresh after shortening a URL
        pollRecentURLs();
    } catch (error) {
        alert('Failed to shorten URL. Verify cluster nodes are operational.');
        console.error(error);
    } finally {
        submitBtn.disabled = false;
        submitBtn.textContent = 'Generate Short Link';
    }
}

// Copy link content to user's system clipboard
function copyLink() {
    const linkText = document.getElementById('result-link').textContent;
    navigator.clipboard.writeText(linkText).then(() => {
        const copyBtn = document.querySelector('.copy-btn');
        const originalText = copyBtn.textContent;
        copyBtn.textContent = 'Copied!';
        setTimeout(() => {
            copyBtn.textContent = originalText;
        }, 2000);
    });
}

// Initialize monitoring polling loops
pollClusterStatus();
pollRecentURLs();
setInterval(pollClusterStatus, 2000);
setInterval(pollRecentURLs, 2500);

