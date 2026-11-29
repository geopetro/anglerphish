let users = []
let teams = []
let teamsLoaded = false
let teamDetail = null

const isAdminRole = () => $("#role").val() == "admin"

let userTeams = []

const teamName = (id) => {
    let t = teams.find((x) => x.id == id)
    return t ? t.name : "Team " + id
}

const renderUserTeams = () => {
    let admin = isAdminRole()
    let tags = userTeams.map((m) => {
        let label = admin ? "Admin" : (m.role == "builder" ? "Builder" : "Operator")
        return "<li class='select2-selection__choice user-team-tag'>" +
            "<span class='select2-selection__choice__remove remove_user_team' role='presentation' data-team-id='" + m.team_id + "'>&times;</span>" +
            escapeHtml(teamName(m.team_id)) + " &middot; " + label + "</li>"
    }).join("")
    $("#userTeamTags").html(tags || "<li class='user-team-empty text-muted'>No teams yet</li>")
    let used = {}
    $.each(userTeams, (i, m) => { used[m.team_id] = true })
    let opts = teams.filter((t) => !used[t.id]).map((t) => "<option value='" + t.id + "'>" + escapeHtml(t.name) + "</option>").join("")
    $("#userTeamPick").html(opts || "<option value=''>All teams added</option>")
    $("#userTeamPick, #userTeamRole, #addUserTeam").prop("disabled", opts == "")
    $("#userTeamRoleCol").toggle(!admin)
    $("#userTeamPickCol").toggleClass("col-xs-6", !admin).toggleClass("col-xs-10", admin)
}

const addUserTeam = (teamId, role) => {
    teamId = parseInt(teamId, 10)
    if (isNaN(teamId) || userTeams.some((m) => m.team_id == teamId)) {
        return
    }
    userTeams.push({team_id: teamId, role: role == "builder" ? "builder" : "operator"})
    renderUserTeams()
}

const defaultTeamId = () => {
    let def = teams.find((t) => t.is_default)
    return def ? def.id : (teams[0] ? teams[0].id : null)
}

const collectUserTeams = () => userTeams.map((m) => ({team_id: m.team_id, role: m.role}))

const toggleAdminNote = () => {
    $("#adminTeamsNote").toggleClass("hidden", !isAdminRole())
    renderUserTeams()
}

// Save attempts to POST or PUT to /users/
const save = (id) => {
    // Validate that the passwords match
    if ($("#password").val() !== $("#confirm_password").val()) {
        modalError("Passwords must match.")
        return
    }
    let user = {
        username: $("#username").val(),
        password: $("#password").val(),
        role: $("#role").val(),
        password_change_required: $("#force_password_change_checkbox").prop('checked'),
        account_locked: $("#account_locked_checkbox").prop('checked')
    }
    if (teamsLoaded) {
        user.teams = collectUserTeams()
    }
    // Submit the user
    if (id != -1) {
        // If we're just editing an existing user,
        // we need to PUT /user/:id
        user.id = id
        api.userId.put(user)
            .success((data) => {
                successFlash("User " + escapeHtml(user.username) + " updated successfully!")
                load()
                dismiss()
                $("#modal").modal('hide')
            })
            .error((data) => {
                modalError(data.responseJSON.message)
            })
    } else {
        // Else, if this is a new user, POST it
        // to /user
        api.users.post(user)
            .success((data) => {
                successFlash("User " + escapeHtml(user.username) + " registered successfully!")
                load()
                dismiss()
                $("#modal").modal('hide')
            })
            .error((data) => {
                modalError(data.responseJSON.message)
            })
    }
}

const dismiss = () => {
    $("#username").val("")
    $("#password").val("")
    $("#confirm_password").val("")
    $("#role").val("")
    $("#force_password_change_checkbox").prop('checked', true)
    $("#account_locked_checkbox").prop('checked', false)
    $("#modal\\.flashes").empty()
    userTeams = []
    renderUserTeams()
    $("#adminTeamsNote").addClass("hidden")
}

const edit = (id) => {
    $("#username").attr("disabled", false);
    $("#modalSubmit").unbind('click').click(() => {
        save(id)
    })
    $("#role").select2()
    $("#teamsLoadError").toggleClass("hidden", teamsLoaded)
    $("#userTeamPicker").toggle(teamsLoaded)
    if (id == -1) {
        $("#userModalLabel").text("New User")
        $("#role").val("user")
        $("#role").trigger("change")
        userTeams = []
        addUserTeam(defaultTeamId(), "operator")
    } else {
        $("#userModalLabel").text("Edit User")
        api.userId.get(id)
            .success((user) => {
                $("#username").val(user.username)
                $("#role").val(user.role.slug)
                $("#role").trigger("change")
                $("#force_password_change_checkbox").prop('checked', user.password_change_required)
                $("#account_locked_checkbox").prop('checked', user.account_locked)
                userTeams = []
                $.each(user.teams || [], (i, m) => {
                    addUserTeam(m.team_id, m.role)
                })
                renderUserTeams()
                if (user.username == "admin") {
                    $("#username").attr("disabled", true);
                }
            })
            .error(function () {
                errorFlash("Error fetching user")
            })
    }
}

const deleteUser = (id) => {
    var user = users.find(x => x.id == id)
    if (!user) {
        return
    }
    if (user.username == "admin") {
        Swal.fire({
            title: "Unable to Delete User",
            text: "The user account " + escapeHtml(user.username) + " cannot be deleted.",
            type: "info"
        });
        return
    }
    Swal.fire({
        title: "Are you sure?",
        text: "This will delete the account for " + escapeHtml(user.username) + " as well as all of the objects they have created.\n\nThis can't be undone!",
        type: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Delete",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        preConfirm: function () {
            return new Promise((resolve, reject) => {
                api.userId.delete(id)
                    .success((msg) => {
                        resolve()
                    })
                    .error((data) => {
                        reject(data.responseJSON.message)
                    })
            })
            .catch(error => {
                Swal.showValidationMessage(error)
              })
        }
    }).then(function (result) {
        if (result.value){
            Swal.fire(
                'User Deleted!',
                "The user account for " + escapeHtml(user.username) + " and all associated objects have been deleted!",
                'success'
            );
        }
        $('button:contains("OK")').on('click', function () {
            location.reload()
        })
    })
}

const impersonate = (id) => {
    var user = users.find(x => x.id == id)
    if (!user) {
        return
    }
    Swal.fire({
        title: "Are you sure?",
        html: "You will be logged out of your account and logged in as <strong>" + escapeHtml(user.username) + "</strong>",
        type: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Swap User",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
    }).then((result) => {
        if (result.value) {

         fetch('/impersonate', {
                method: 'post',
                body: "username=" + user.username + "&csrf_token=" + encodeURIComponent(csrf_token),
                headers: {
                    'Content-Type': 'application/x-www-form-urlencoded',
                  },
          }).then((response) => {
                if (response.status == 200) {
                    Swal.fire({
                        title: "Success!",
                        html: "Successfully changed to user <strong>" + escapeHtml(user.username) + "</strong>.",
                        type: "success",
                        showCancelButton: false,
                        confirmButtonText: "Home",
                        allowOutsideClick: false,
                    }).then((result) => {
                        if (result.value) {
                            window.location.href = "/"
                        }});
                } else {
                    Swal.fire({
                        title: "Error!",
                        type: "error",
                        html: "Failed to change to user <strong>" + escapeHtml(user.username) + "</strong>.",
                        showCancelButton: false,
                    })
                }
            })
        }
      })
}

const memberUsername = (userId) => {
    let u = users.find((x) => x.id == userId)
    return u ? u.username : "deleted user"
}

const renderTeamMembers = () => {
    let tags = (teamDetail.members || []).map((m) => {
        let label = m.is_admin ? "Admin" : (m.role == "builder" ? "Builder" : "Operator")
        let title = m.is_admin ? " title='Admins can do everything in every workspace'" : ""
        return "<li class='select2-selection__choice user-team-tag'" + title + ">" +
            "<span class='select2-selection__choice__remove remove_team_member' role='presentation' data-user-id='" + m.user_id + "'>&times;</span>" +
            escapeHtml(memberUsername(m.user_id)) + " &middot; " + label + "</li>"
    }).join("")
    $("#teamMemberTags").html(tags || "<li class='user-team-empty text-muted'>No members yet</li>")
    let inTeam = {}
    $.each(teamDetail.members || [], (i, m) => { inTeam[m.user_id] = true })
    let opts = users.filter((u) => !inTeam[u.id]).map((u) => "<option value='" + u.id + "'>" + escapeHtml(u.username) + "</option>").join("")
    $("#teamAddUser").html(opts || "<option value=''>All users added</option>")
    $("#teamAddUser, #teamAddRole, #teamAddMember").prop("disabled", opts == "")
    updateTeamRolePicker()
}

const updateTeamRolePicker = () => {
    let u = users.find((x) => x.id == $("#teamAddUser").val())
    let admin = !!u && u.role && u.role.slug == "admin"
    $("#teamAddRoleCol").toggle(!admin)
    $("#teamAddUserCol").toggleClass("col-xs-6", !admin).toggleClass("col-xs-10", admin)
}

const teamModalError = (message) => {
    $("#teamModal\\.flashes").empty().append("<div style=\"text-align:center\" class=\"alert alert-danger\">" +
        "<i class=\"fa fa-exclamation-circle\"></i> " + escapeHtml(message) + "</div>")
}

const refreshTeamDetail = () => {
    api.teamId.get(teamDetail.team.id)
        .success((data) => {
            teamDetail = data
            renderTeamMembers()
            loadTeams()
        })
        .error((data) => {
            teamModalError(data.responseJSON.message)
        })
}

const editTeam = (id) => {
    $("#teamModal\\.flashes").empty()
    teamDetail = null
    $("#teamModalSubmit").unbind('click').click(() => {
        saveTeam(id)
    })
    if (id == -1) {
        $("#teamModalLabel").text("New Team")
        $("#teamName").val("")
        $("#teamMembersSection").addClass("hidden")
    } else {
        $("#teamModalLabel").text("Edit Team")
        $("#teamMembersSection").removeClass("hidden")
        api.teamId.get(id)
            .success((data) => {
                teamDetail = data
                $("#teamName").val(data.team.name)
                renderTeamMembers()
            })
            .error(() => {
                teamModalError("Error fetching team")
            })
    }
}

const saveTeam = (id) => {
    let name = $("#teamName").val()
    let req = id == -1 ? api.teams.post({ name: name }) : api.teamId.put({ id: parseInt(id, 10), name: name })
    req.success(() => {
        successFlash("Team " + escapeHtml(name) + " saved successfully!")
        loadTeams()
        $("#teamModal").modal('hide')
    })
    .error((data) => {
        teamModalError(data.responseJSON.message)
    })
}

const deleteTeam = (id) => {
    let team = teams.find((x) => x.id == id)
    if (!team) {
        return
    }
    Swal.fire({
        title: "Are you sure?",
        text: "This will delete the team " + escapeHtml(team.name) + ".",
        type: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Delete",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        preConfirm: function () {
            return new Promise((resolve, reject) => {
                api.teamId.delete(id)
                    .success(() => {
                        resolve()
                    })
                    .error((data) => {
                        reject(data.responseJSON.message)
                    })
            })
            .catch(error => {
                Swal.showValidationMessage(error)
            })
        }
    }).then(function (result) {
        if (result.value) {
            Swal.fire('Team Deleted!', "The team " + escapeHtml(team.name) + " has been deleted.", 'success')
            loadTeams()
        }
    })
}

const loadTeams = () => {
    $("#teamTable").hide()
    $("#teamLoading").show()
    api.teams.get()
        .success((ts) => {
            teams = ts
            teamsLoaded = ts.length > 0
            $("#teamLoading").hide()
            $("#teamTable").show()
            let teamTable = $("#teamTable").DataTable({
                destroy: true,
                columnDefs: [{
                    orderable: false,
                    targets: "no-sort"
                }]
            });
            teamTable.clear();
            let teamRows = []
            $.each(teams, (i, team) => {
                teamRows.push([
                    escapeHtml(team.name) + (team.is_default ? " <span class='label label-default'>Default</span>" : ""),
                    team.member_count,
                    team.campaign_count,
                    "<div class='pull-right'>" +
                    "<button class='btn btn-primary edit_team_button' data-toggle='modal' data-backdrop='static' data-target='#teamModal' data-team-id='" + team.id + "'>" +
                    "<i class='fa fa-pencil'></i></button> " +
                    "<button class='btn btn-danger delete_team_button' data-team-id='" + team.id + "'>" +
                    "<i class='fa fa-trash-o'></i></button></div>"
                ])
            })
            teamTable.rows.add(teamRows).draw();
        })
        .error(() => {
            $("#teamLoading").hide()
            errorFlash("Error fetching teams")
        })
}

const load = () => {
    $("#userTable").hide()
    $("#loading").show()
    api.users.get()
        .success((us) => {
            users = us
            $("#loading").hide()
            $("#userTable").show()
            let userTable = $("#userTable").DataTable({
                destroy: true,
                columnDefs: [{
                    orderable: false,
                    targets: "no-sort"
                }]
            });
            userTable.clear();
            userRows = []
            $.each(users, (i, user) => {
                lastlogin = ""
                if (user.last_login != "0001-01-01T00:00:00Z") {
                    lastlogin = moment(user.last_login).format('MMMM Do YYYY, h:mm:ss a')
                }
                userRows.push([
                    escapeHtml(user.username),
                    escapeHtml(user.role.name),
                    lastlogin,
                    "<div class='pull-right'>\
                    <button class='btn btn-warning impersonate_button' data-user-id='" + user.id + "'>\
                    <i class='fa fa-retweet'></i>\
                    </button>\
                    <button class='btn btn-primary edit_button' data-toggle='modal' data-backdrop='static' data-target='#modal' data-user-id='" + user.id + "'>\
                    <i class='fa fa-pencil'></i>\
                    </button>\
                    <button class='btn btn-danger delete_button' data-user-id='" + user.id + "'>\
                    <i class='fa fa-trash-o'></i>\
                    </button></div>"
                ])
            })
            userTable.rows.add(userRows).draw();
        })
        .error(() => {
            errorFlash("Error fetching users")
        })
}

$(document).ready(function () {
    loadTeams()
    load()
    // Setup the event listeners
    $("#modal").on("hide.bs.modal", function () {
        dismiss();
    });
    // Select2 Defaults
    $.fn.select2.defaults.set("width", "100%");
    $.fn.select2.defaults.set("dropdownParent", $("#role-select"));
    $.fn.select2.defaults.set("theme", "bootstrap");
    $.fn.select2.defaults.set("sorter", function (data) {
        return data.sort(function (a, b) {
            if (a.text.toLowerCase() > b.text.toLowerCase()) {
                return 1;
            }
            if (a.text.toLowerCase() < b.text.toLowerCase()) {
                return -1;
            }
            return 0;
        });
    })
    $("#new_button").on("click", function () {
        edit(-1)
    })
    $("#role").on("change", toggleAdminNote)
    $("#addUserTeam").on("click", function () {
        addUserTeam($("#userTeamPick").val(), isAdminRole() ? "operator" : $("#userTeamRole").val())
    })
    $("#userTeamTags").on("click", ".remove_user_team", function () {
        let id = parseInt($(this).attr("data-team-id"), 10)
        userTeams = userTeams.filter((m) => m.team_id != id)
        renderUserTeams()
    })
    $("#new_team_button").on("click", function () {
        editTeam(-1)
    })
    $("#teamTable").on('click', '.edit_team_button', function () {
        editTeam($(this).attr('data-team-id'))
    })
    $("#teamTable").on('click', '.delete_team_button', function () {
        deleteTeam($(this).attr('data-team-id'))
    })
    $("#teamAddMember").on("click", function () {
        let uid = $("#teamAddUser").val()
        if (!uid || !teamDetail) {
            return
        }
        let u = users.find((x) => x.id == uid)
        let admin = u && u.role && u.role.slug == "admin"
        api.teamId.putMember(teamDetail.team.id, parseInt(uid, 10), admin ? "operator" : $("#teamAddRole").val())
            .success(refreshTeamDetail)
            .error((data) => teamModalError(data.responseJSON.message))
    })
    $("#teamAddUser").on("change", updateTeamRolePicker)
    $("#teamMemberTags").on("click", ".remove_team_member", function () {
        api.teamId.deleteMember(teamDetail.team.id, $(this).attr("data-user-id"))
            .success(refreshTeamDetail)
            .error((data) => teamModalError(data.responseJSON.message))
    })
    $("#userTable").on('click', '.edit_button', function (e) {
        edit($(this).attr('data-user-id'))
    })
    $("#userTable").on('click', '.delete_button', function (e) {
        deleteUser($(this).attr('data-user-id'))
    })
    $("#userTable").on('click', '.impersonate_button', function (e) {
        impersonate($(this).attr('data-user-id'))
    })
});
