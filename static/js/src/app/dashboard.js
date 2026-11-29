var campaigns = []
var currentCampaignFilter = 'all' // Global filter state

// statuses is a helper map to point result statuses to ui classes
var statuses = {
    "Email Sent": {
        color: "#1abc9c",
        label: "label-success",
        icon: "fa-envelope",
        point: "ct-point-sent"
    },
    "Emails Sent": {
        color: "#1abc9c",
        label: "label-success",
        icon: "fa-envelope",
        point: "ct-point-sent"
    },
    "In progress": {
        label: "label-primary"
    },
    "Queued": {
        label: "label-info"
    },
    "Completed": {
        label: "label-success"
    },
    "Email Opened": {
        color: "#f9bf3b",
        label: "label-warning",
        icon: "fa-envelope",
        point: "ct-point-opened"
    },
    "Attachment Opened": {
        color: "#f0ad4e",
        label: "label-warning",
        icon: "fa-paperclip",
        point: "ct-point-attachment-opened"
    },
    "Email Reported": {
        color: "#45d6ef",
        label: "label-warning",
        icon: "fa-bullhorne",
        point: "ct-point-reported"
    },
    "Email Replied": {
        color: "#E67E22",
        label: "label-info",
        icon: "fa-reply",
        point: "ct-point-replied"
    },
    "Macro Executed": {
        color: "#c0392b",
        label: "label-danger",
        icon: "fa-file-code-o",
        point: "ct-point-macro-executed"
    },
    "Clicked Link": {
        color: "#F39C12",
        label: "label-clicked",
        icon: "fa-mouse-pointer",
        point: "ct-point-clicked"
    },
    "Success": {
        color: "#f05b4f",
        label: "label-danger",
        icon: "fa-exclamation",
        point: "ct-point-clicked"
    },
    "Error": {
        color: "#6c7a89",
        label: "label-default",
        icon: "fa-times",
        point: "ct-point-error"
    },
    "Error Sending Email": {
        color: "#6c7a89",
        label: "label-default",
        icon: "fa-times",
        point: "ct-point-error"
    },
    "Submitted Data": {
        color: "#f05b4f",
        label: "label-danger",
        icon: "fa-exclamation",
        point: "ct-point-clicked"
    },
    "Unknown": {
        color: "#6c7a89",
        label: "label-default",
        icon: "fa-question",
        point: "ct-point-error"
    },
    "Sending": {
        color: "#428bca",
        label: "label-primary",
        icon: "fa-spinner",
        point: "ct-point-sending"
    },
    "Campaign Created": {
        label: "label-success",
        icon: "fa-rocket"
    },
    "SMS Sent": {
        color: "#1abc9c",
        label: "label-success",
        icon: "fa-mobile",
        point: "ct-point-sent"
    }
}

var statsMapping = {
    "sent": "Email Sent",
    "opened": "Email Opened",
    "opened_attachment": "Attachment Opened",
    "macro_executed": "Macro Executed",
    "email_reported": "Email Reported",
    "clicked": "Clicked Link",
    "submitted_data": "Submitted Data",
    "replied": "Email Replied",
    "sms_sent": "SMS Sent",
}

function deleteCampaign(idx) {
    if (confirm("Delete " + campaigns[idx].name + "?")) {
        api.campaignId.delete(campaigns[idx].id)
            .success(function (data) {
                successFlash(data.message)
                location.reload()
            })
    }
}

/* Renders a donut ring for a stat card: the colour-filled arc plus the count
   (large) and percentage (small) stacked in the centre. The stat name lives in
   the card header, so the chart itself has no title. */
function renderPieChart(chartopts) {
    var pct = Math.round(chartopts['data'][0].y) + '%';
    var color = chartopts['colors'][0];

    function drawCenter(chart) {
        var rend = chart.renderer,
            pie = chart.series[0],
            cx = chart.plotLeft + pie.center[0],
            cy = chart.plotTop + pie.center[1];
        chart.kpiPct = rend.text(pct, cx, cy + 7).attr({
            'text-anchor': 'middle',
            'font-size': '20px',
            'font-weight': 'bold',
            'fill': color,
            'font-family': 'Helvetica,Arial,sans-serif'
        }).add();
    }

    return Highcharts.chart(chartopts['elemId'], {
        chart: {
            type: 'pie',
            backgroundColor: 'transparent',
            margin: [0, 0, 0, 0],
            spacing: [0, 0, 0, 0],
            events: {
                load: function () { drawCenter(this); },
                render: function () {
                    if (this.kpiPct) { this.kpiPct.attr({ text: pct }); }
                }
            }
        },
        title: { text: null },
        plotOptions: {
            pie: {
                innerSize: '78%',
                borderWidth: 0,
                dataLabels: { enabled: false },
                states: { hover: { halo: { size: 0 } } }
            }
        },
        credits: { enabled: false },
        // No tooltip: the card already shows the title, count, percent and
        // "x of N", so there is nothing extra to reveal on hover.
        tooltip: { enabled: false },
        series: [{
            data: chartopts['data'],
            colors: chartopts['colors'],
        }]
    })
}

var dashboardGroups = [
    { name: "Delivery", color: "#1abc9c", keys: ["sent", "sms_sent"] },
    { name: "Main path", color: "#f0ad4e", keys: ["opened", "clicked", "submitted_data"] },
    { name: "Other risky actions", color: "#E67E22", keys: ["opened_attachment", "macro_executed", "replied"] },
    { name: "Reporting", color: "#45d6ef", keys: ["email_reported"] }
];

// computeDashboardStats aggregates email and SMS campaigns into the stage
// results shared by the donut and bar views. Generic campaigns are only
// summarised separately because their counts are per link, not per person.
function computeDashboardStats(campaigns) {
    const emailOnlyStats = ["opened", "opened_attachment", "macro_executed", "replied", "email_reported"];

    let t = { emailRecipients: 0, smsRecipients: 0, emailSent: 0, smsSent: 0, clicked: 0, submitted: 0 };
    let c = {};
    emailOnlyStats.forEach(k => c[k] = 0);
    let generic = { links: 0, clicks: 0, submissions: 0, campaigns: 0 };

    campaigns.forEach(campaign => {
        const stats = campaign.stats || {};
        if (campaign.type === "generic") {
            generic.campaigns++;
            generic.links += stats.total || 0;
            generic.clicks += stats.clicked || 0;
            generic.submissions += stats.submitted_data || 0;
            return;
        }
        t.clicked += stats.clicked || 0;
        t.submitted += stats.submitted_data || 0;
        if (campaign.type === "sms") {
            t.smsRecipients += stats.total || 0;
            t.smsSent += stats.sent || 0;
            return;
        }
        t.emailRecipients += stats.total || 0;
        t.emailSent += stats.sent || 0;
        emailOnlyStats.forEach(k => c[k] += stats[k] || 0);
    });

    const msgSent = t.emailSent + t.smsSent;
    const defs = {
        sent: { count: t.emailSent, den: t.emailRecipients, cap: "of email recipients" },
        sms_sent: { count: t.smsSent, den: t.smsRecipients, cap: "of SMS recipients" },
        clicked: { count: t.clicked, den: msgSent, cap: "of messages sent" },
        submitted_data: { count: t.submitted, den: msgSent, cap: "of messages sent" }
    };
    emailOnlyStats.forEach(k => defs[k] = { count: c[k], den: t.emailSent, cap: "of emails sent" });

    let items = [];
    dashboardGroups.forEach(function (group) {
        group.keys.forEach(function (key) {
            const d = defs[key];
            const label = statsMapping[key];
            const item = {
                key: key,
                label: label,
                group: group.name,
                count: d.count,
                den: d.den,
                cap: d.cap,
                percent: d.den > 0 ? (d.count / d.den) * 100 : 0,
                color: (statuses[label] && statuses[label].color) || "#888"
            };
            if (key === "submitted_data") {
                const p = t.clicked > 0 ? Math.round((t.submitted / t.clicked) * 100) : 0;
                item.cap = p + "% of those who clicked";
            }
            items.push(item);
        });
    });

    return { items: items, generic: generic };
}

function renderGenericLine(generic) {
    var $g = $("#eo_generic");
    if (generic.campaigns <= 0) {
        $g.hide().empty();
        return;
    }
    var stat = function (n, one, many, icon, color) {
        return $("<span class='eo-generic-stat'>").css("color", color)
            .append($("<i class='fa'>").addClass(icon))
            .append($("<b>").text(n))
            .append($("<span>").text(n === 1 ? one : many))
    }
    $g.empty()
        .append($("<span class='eo-group-label'>").text("Generic campaigns").attr("title", "Counted per link, not per person"))
        .append(stat(generic.links, "link", "links", "fa-link", "#16a085"))
        .append(stat(generic.clicks, "click", "clicks", "fa-mouse-pointer", statuses["Clicked Link"].color))
        .append(stat(generic.submissions, "submission", "submissions", "fa-exclamation-circle", statuses["Submitted Data"].color))
        .css("display", "flex");
}

// Tracks rendered stats charts by container id so a re-render (e.g. toggling
// views) destroys the previous instance instead of stacking a new chart on top
// of it.
var dashboardStatsCharts = {};

function destroyStatsChart(elemId) {
    if (dashboardStatsCharts[elemId]) {
        try { dashboardStatsCharts[elemId].destroy(); } catch (e) { /* ignore */ }
        delete dashboardStatsCharts[elemId];
    }
}

function generateStatsPieCharts(campaigns) {
    const result = computeDashboardStats(campaigns);
    renderGenericLine(result.generic);
    if (!campaigns.length) {
        return;
    }
    result.items.forEach(function (item) {
        const elemId = item.key + '_chart';
        const stats_data = [
            { name: item.label, y: item.percent, count: item.count },
            { name: '', y: 100 - item.percent }
        ];
        $("#" + item.key + "_frac").text(item.count + " of " + item.den);
        $("#" + item.key + "_cap").text(item.cap);
        try {
            destroyStatsChart(elemId);
            dashboardStatsCharts[elemId] = renderPieChart({
                elemId: elemId,
                name: item.key,
                data: stats_data,
                // Track colour is theme-neutral so the ring reads on light and dark.
                colors: [item.color, "rgba(127,127,127,0.25)"]
            });
        } catch (e) {
            console.error("Error rendering chart for", item.key, e);
        }
    });
}

// generateFunnelChart lists each stage as a row: its icon and name, a bar
// filled to its rate, and the count out of everyone who could reach that stage.
var dashboardStatIcons = {
    sent: "fa-envelope-o", sms_sent: "fa-comment-o", opened: "fa-envelope-open-o",
    opened_attachment: "fa-paperclip", macro_executed: "fa-file-code-o",
    clicked: "fa-mouse-pointer", submitted_data: "fa-exclamation-circle",
    replied: "fa-reply", email_reported: "fa-bullhorn"
};

function generateFunnelChart(campaigns) {
    const result = computeDashboardStats(campaigns);
    var $rows = $("#funnel_chart").empty();
    renderGenericLine(result.generic);
    if (!campaigns.length) {
        return;
    }
    var lastGroup = null;
    result.items.forEach(function (i) {
        if (i.group !== lastGroup) {
            lastGroup = i.group;
            var g = dashboardGroups.filter(function (x) { return x.name === i.group; })[0];
            $("<div class='eo-group-label'>").css("color", g.color).text(g.name).appendTo($rows);
        }
        $("<div class='eo-row'>")
            .append($("<span class='eo-label'>")
                .append($("<i class='fa' aria-hidden='true'>").addClass(dashboardStatIcons[i.key]).css("color", i.color))
                .append($("<span>").text(i.label)))
            .append($("<span class='eo-track'>")
                .append($("<span class='eo-bar'>").css({ width: Math.min(i.percent, 100) + "%", background: i.color })))
            .append($("<span class='eo-val'>")
                .append($("<strong>").text(i.count))
                .append($("<span class='eo-pct'>").text("/" + i.den + " (" + Math.round(i.percent) + "%)"))
                .append($("<span class='eo-cap'>").text(i.cap)))
            .appendTo($rows);
    });
}

// Dashboard stats view toggle (funnel vs donuts), remembered per browser.
// Reading/writing localStorage is wrapped so a blocked or private store never
// breaks the dashboard.
var DASHBOARD_VIEW_KEY = 'gophish.dashboard.statsView';

function getDashboardView() {
    try {
        var v = localStorage.getItem(DASHBOARD_VIEW_KEY);
        if (v === 'donuts' || v === 'funnel') {
            return v;
        }
    } catch (e) { /* ignore */ }
    return 'funnel'; // default
}

function setDashboardView(view, campaigns) {
    try {
        localStorage.setItem(DASHBOARD_VIEW_KEY, view);
    } catch (e) { /* ignore */ }

    if (view === 'donuts') {
        $("#funnel_view").hide();
        $("#donuts_view").show();
        $("#view-donuts").addClass('active').siblings().removeClass('active');
        generateStatsPieCharts(campaigns);
    } else {
        $("#donuts_view").hide();
        $("#funnel_view").show();
        $("#view-funnel").addClass('active').siblings().removeClass('active');
        generateFunnelChart(campaigns);
    }
    // Highcharts needs a reflow after its container becomes visible, otherwise
    // it renders at the width it had while hidden (often zero).
    setTimeout(function () {
        $.each(Highcharts.charts, function (i, c) {
            if (c) { c.reflow(); }
        });
    }, 0);
}

function generateTimelineChart(campaigns) {
    var overview_data = []
    $.each(campaigns, function (i, campaign) {
        var campaign_date = moment.utc(campaign.created_date).local()
        // Add it to the chart data
        campaign.y = 0
        // Count all success indicators: clicked, submitted data, and replied
        campaign.y += (campaign.stats.clicked || 0)
        campaign.y += (campaign.stats.submitted_data || 0)
        campaign.y += (campaign.stats.replied || 0)
        // Calculate percentage and cap at 100% (since users can trigger multiple events)
        campaign.y = Math.min(100, Math.floor((campaign.y / campaign.stats.total) * 100))
        // Add the data to the overview chart
        overview_data.push({
            campaign_id: campaign.id,
            name: campaign.name,
            x: campaign_date.valueOf(),
            y: campaign.y
        })
    })
    Highcharts.chart('overview_chart', {
        chart: {
            zoomType: 'x',
            type: 'areaspline'
        },
        title: {
            text: 'Phishing Success Overview'
        },
        xAxis: {
            type: 'datetime',
            dateTimeLabelFormats: {
                second: '%l:%M:%S',
                minute: '%l:%M',
                hour: '%l:%M',
                day: '%b %d, %Y',
                week: '%b %d, %Y',
                month: '%b %Y'
            }
        },
        yAxis: {
            min: 0,
            max: 100,
            title: {
                text: "% of Success"
            }
        },
        tooltip: {
            formatter: function () {
                return Highcharts.dateFormat('%A, %b %d %l:%M:%S %P', new Date(this.x)) +
                    '<br>' + this.point.name + '<br>% Success: <b>' + this.y + '%</b>'
            }
        },
        legend: {
            enabled: false
        },
        plotOptions: {
            series: {
                marker: {
                    enabled: true,
                    symbol: 'circle',
                    radius: 3
                },
                cursor: 'pointer',
                point: {
                    events: {
                        click: function (e) {
                            window.location.href = "/campaigns/" + this.campaign_id
                        }
                    }
                }
            }
        },
        credits: {
            enabled: false
        },
        series: [{
            data: overview_data,
            color: "#f05b4f",
            fillOpacity: 0.5
        }]
    })
}

$(document).ready(function () {
    Highcharts.setOptions({
        global: {
            useUTC: false
        }
    })
    api.campaigns.summary()
        .success(function (data) {
            $("#loading").hide()
            campaigns = data.campaigns
            if (campaigns.length > 0) {
                $("#dashboard").show()
                // Create the overview chart data
                campaignTable = $("#campaignTable").DataTable({
                    columnDefs: [{
                        orderable: false,
                        targets: "no-sort"
                    }],
                    order: [
                        [1, "desc"]
                    ]
                });

                // DataTables keeps only the current page's rows in the DOM, so
                // tooltips must be (re)initialised on every draw (pagination/sort/
                // search) — otherwise later-page rows fall back to the native
                // title tooltip. Idempotent: Bootstrap keeps existing instances.
                campaignTable.on('draw', function () {
                    $('#campaignTable').find('[data-toggle="tooltip"]').tooltip();
                });

                campaignRows = []
                $.each(campaigns, function (i, campaign) {
                    var campaign_date = moment(campaign.created_date).format('MMMM Do YYYY, h:mm:ss a')
                    var statusObj = statuses[campaign.status] || {};
                    var label = statusObj.label || "label-default";
                    //section for tooltips on the status of a campaign to show some quick stats
                    var launchDate;
                    
                    // Determine campaign types
                    var isSMSCampaign = campaign.type === "sms";
                    var isGenericCampaign = campaign.type === "generic";
                    
                    if (moment(campaign.launch_date).isAfter(moment())) {
                        launchDate = "Scheduled to start: " + moment(campaign.launch_date).format('MMMM Do YYYY, h:mm:ss a')
                        var quickStats = launchDate + "<br><br>" + "Number of recipients: " + campaign.stats.total
                    } else {
                        launchDate = "Launch Date: " + moment(campaign.launch_date).format('MMMM Do YYYY, h:mm:ss a')
                        
                        // Status tooltip is kept to schedule/size/delivery only;
                        // the per-stage engagement counts live in the dots tooltip.
                        var quickStats;
                        if (isGenericCampaign) {
                            quickStats = launchDate + "<br>" +
                                "Number of links: " + (campaign.stats.total || 0);
                        } else {
                            quickStats = launchDate + "<br>" +
                                "Number of recipients: " + (campaign.stats.total || 0) + "<br>" +
                                "Errors: " + (campaign.stats.error || 0);
                        }
                    }
                    // Determine campaign type icon
                    var campaignTypeIcon;
                    if (isGenericCampaign) {
                        campaignTypeIcon = '<i class="fa fa-link" title="Generic Link Campaign" style="margin-right: 5px;"></i>';
                    } else if (isSMSCampaign) {
                        campaignTypeIcon = '<i class="fa fa-mobile" title="SMS Campaign" style="font-size: 1.2em; margin-right: 5px;"></i>';
                    } else {
                        campaignTypeIcon = '<i class="fa fa-envelope" title="Email Campaign" style="margin-right: 5px;"></i>';
                    }
                    
                    // For generic and SMS campaigns, show "-" for email-specific columns
                    var sentValue = isGenericCampaign ? "-" : (campaign.stats.sent || 0);
                    var openedValue = (isGenericCampaign || isSMSCampaign) ? "-" : campaign.stats.opened;
                    var repliedValue = (isGenericCampaign || isSMSCampaign) ? "-" : (campaign.stats.replied || 0);
                    var reportedValue = (isGenericCampaign || isSMSCampaign) ? "-" : campaign.stats.email_reported;
                    var attachmentValue = (isGenericCampaign || isSMSCampaign) ? "-" : (campaign.stats.opened_attachment || 0);
                    var macroValue = (isGenericCampaign || isSMSCampaign) ? "-" : (campaign.stats.macro_executed || 0);

                    // One dot per stage (order follows stageDefs below): filled +
                    // coloured when the stage happened, hollow when not, dotted
                    // when N/A for the campaign type. Exact counts are in the
                    // cell's hover title.
                    var stageDefs = [
                        { v: sentValue, hex: "#1abc9c", label: "Sent" },
                        { v: openedValue, hex: "#f9bf3b", label: "Opened" },
                        { v: campaign.stats.clicked, hex: "#F39C12", label: "Clicked" },
                        { v: campaign.stats.submitted_data, hex: "#f05b4f", label: "Submitted" },
                        { v: attachmentValue, hex: "#f0ad4e", label: "Attachment Opened" },
                        { v: macroValue, hex: "#c0392b", label: "Macro Executed" },
                        { v: repliedValue, hex: "#E67E22", label: "Replied" },
                        { v: reportedValue, hex: "#45d6ef", label: "Reported" }
                    ];
                    var dots = "", tip = [];
                    $.each(stageDefs, function (di, s) {
                        var dot;
                        if (s.v === "-") {
                            dot = '<span class="stage-dot stage-dot-na"></span>';
                            tip.push(s.label + ": n/a");
                        } else {
                            var n = s.v || 0;
                            if (n > 0) {
                                dot = '<span class="stage-dot" style="background:' + s.hex + ';border-color:' + s.hex + '"></span>';
                            } else {
                                dot = '<span class="stage-dot stage-dot-empty"></span>';
                            }
                            tip.push(s.label + ": " + n);
                        }
                        // Each dot sits in a fixed-width cell so it lines up under
                        // the matching header icon.
                        dots += '<span class="stage-cell">' + dot + '</span>';
                    });
                    var stagesCell = '<span class="stage-dots" data-toggle="tooltip" data-html="true" data-placement="top" title="' + tip.join("<br>") + '">' + dots + '</span>';

                    // Add it to the list
                    campaignRows.push([
                        campaignTypeIcon + escapeHtml(campaign.name),
                        campaign_date,
                        stagesCell,
                        "<span class=\"label " + label + "\" data-toggle=\"tooltip\" data-placement=\"right\" data-html=\"true\" title=\"" + quickStats + "\">" + campaign.status + "</span>",
                        "<div class='pull-right'><a class='btn btn-primary' href='/campaigns/" + campaign.id + "' data-toggle='tooltip' data-placement='left' title='View Results'>\
                    <i class='fa fa-bar-chart'></i>\
                    </a>\
                    <button class='btn btn-danger' onclick='deleteCampaign(" + i + ")' data-toggle='tooltip' data-placement='left' title='Delete Campaign'>\
                    <i class='fa fa-trash-o'></i>\
                    </button></div>"
                    ])
                })
                $('[data-toggle="tooltip"]').tooltip()
                campaignTable.rows.add(campaignRows).draw()
                
                // Add campaign type as a data attribute to each row for filtering
                campaignTable.rows().every(function(rowIdx) {
                    var campaign = campaigns[rowIdx];
                    $(this.node()).attr('data-campaign-type', campaign.type || 'email');
                });
                
                // Register persistent filter function
                $.fn.dataTable.ext.search.push(
                    function(settings, data, dataIndex) {
                        // If showing all campaigns, don't filter
                        if (currentCampaignFilter === 'all') {
                            return true;
                        }
                        
                        // Get the campaign type for this row
                        var rowNode = campaignTable.row(dataIndex).node();
                        var campaignType = $(rowNode).attr('data-campaign-type') || 'email';
                        
                        // Apply filter based on current filter state
                        if (currentCampaignFilter === 'email') {
                            return campaignType !== 'sms' && campaignType !== 'generic';
                        } else if (currentCampaignFilter === 'sms') {
                            return campaignType === 'sms';
                        } else if (currentCampaignFilter === 'generic') {
                            return campaignType === 'generic';
                        }
                        
                        return true;
                    }
                );
                
                // Setup filter buttons with persistent filtering
                $("#filter-all").on("click", function() {
                    $(this).addClass('active').siblings().removeClass('active');
                    currentCampaignFilter = 'all';
                    campaignTable.draw();
                });
                
                $("#filter-email").on("click", function() {
                    $(this).addClass('active').siblings().removeClass('active');
                    currentCampaignFilter = 'email';
                    campaignTable.draw();
                });
                
                $("#filter-sms").on("click", function() {
                    $(this).addClass('active').siblings().removeClass('active');
                    currentCampaignFilter = 'sms';
                    campaignTable.draw();
                });
                
                $("#filter-generic").on("click", function() {
                    $(this).addClass('active').siblings().removeClass('active');
                    currentCampaignFilter = 'generic';
                    campaignTable.draw();
                });
                
                // The stats charts are drawn by the view toggle below (it renders only the active view).
                generateTimelineChart(campaigns)

                $("#view-funnel").on("click", function () {
                    setDashboardView('funnel', campaigns);
                });
                $("#view-donuts").on("click", function () {
                    setDashboardView('donuts', campaigns);
                });
                // Render the remembered (or default) view.
                setDashboardView(getDashboardView(), campaigns);
            } else {
                $("#emptyMessage").show()
            }
        })
        .error(function () {
            errorFlash("Error fetching campaigns")
        })
})
