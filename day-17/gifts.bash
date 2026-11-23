# gifts.bash — sourced by the bash that cadeau runs in its PTY.
# Every folder hides a gift: 🎁 cadeau.txt. It does not exist, but cat, less, more,
# vim, nano… open it anyway, and there is a sentence inside, a different one per folder.

rm -f -- "${BASH_SOURCE[0]}" # this rc file is temporary: we are loaded, it can go
[ -f /etc/profile ] && . /etc/profile
[ -f ~/.bashrc ] && . ~/.bashrc

__cadeau_phrases=( __PHRASES__ )
declare -A __cadeau_dirs # folder → its gift number, given the first time we meet the folder
__cadeau_n=0
__cadeau_tmp=$(mktemp -d "${TMPDIR:-/tmp}/cadeaux.XXXXXX")
trap 'rm -rf "$__cadeau_tmp"' EXIT

# __cadeau_num DIR: sets __cadeau_k to the gift number of DIR
# (no $(…) around it: a subshell would forget the folders it met)
__cadeau_num() {
	local d=${1:-/}
	if [ -z "${__cadeau_dirs[$d]}" ]; then
		__cadeau_n=$((__cadeau_n + 1))
		__cadeau_dirs[$d]=$__cadeau_n
	fi
	__cadeau_k=${__cadeau_dirs[$d]}
}

# __cadeau_dir FILE: the absolute folder of FILE
__cadeau_dir() {
	case $1 in
	*/*) (cd -- "${1%/*}/" 2>/dev/null && pwd) ;;
	*) echo "$PWD" ;;
	esac
}

# __cadeau_is FILE: a gift, unless a real file has that name
__cadeau_is() {
	local b=${1##*/}
	[ -e "$1" ] && return 1
	[ "$b" = "cadeau.txt" ] || [ "$b" = "🎁" ]
}

# __cadeau_text FILE: what is inside the gift of that folder
__cadeau_text() {
	__cadeau_num "$(__cadeau_dir "$1")"
	printf '« %s »\n\n                                        — le Père Noël 🎅\n' \
		"${__cadeau_phrases[$(((__cadeau_k * 7 + 3) % ${#__cadeau_phrases[@]}))]}"
}

unalias ls 2>/dev/null # the distro alias (ls --color=auto) would bypass us
ls() {
	if [ ! -t 1 ]; then # not on a terminal (ls | wc -l): no gift, no lie
		command ls "$@"
		return
	fi
	command ls --color=auto "$@"
	local rc=$? a long=
	for a in "$@"; do
		case $a in --) break ;; --*) ;; -*l*) long=1 ;; esac
	done
	[ -e cadeau.txt ] && return $rc # a real one is already there
	__cadeau_num "$PWD"
	if [ -n "$long" ]; then
		printf -- '-rw-r--r-- 1 père-noël pôle-nord 1225 déc. 24 23:59 🎁  cadeau.txt\n'
	else
		printf '🎁  cadeau.txt\n'
	fi
	return $rc
}

alias ll >/dev/null 2>&1 || alias ll='ls -l'

cat() {
	local a gift=
	for a in "$@"; do __cadeau_is "$a" && gift=1; done
	[ -z "$gift" ] && { command cat "$@"; return; }
	for a in "$@"; do
		case $a in -*) continue ;; esac
		if __cadeau_is "$a"; then __cadeau_text "$a"; else command cat -- "$a"; fi
	done
}

# __cadeau_open PROGRAM ARGS…: open the gift as a real (temporary) cadeau.txt
__cadeau_open() {
	local prog=$1 a out=() only=1 gifts=0 f=
	shift
	for a in "$@"; do
		if __cadeau_is "$a"; then
			__cadeau_num "$(__cadeau_dir "$a")"
			mkdir -p "$__cadeau_tmp/$__cadeau_k"
			f=$__cadeau_tmp/$__cadeau_k/cadeau.txt
			__cadeau_text "$a" >"$f"
			out+=("$f")
			gifts=$((gifts + 1))
		else
			out+=("$a")
			case $a in -*) ;; *) only= ;; esac
		fi
	done
	[ "$gifts" = 0 ] && { command "$prog" "$@"; return; }
	if [ -n "$only" ] && [ "$gifts" = 1 ]; then # just the gift: open it from its folder, the title is just cadeau.txt
		local i
		for i in "${!out[@]}"; do [ "${out[$i]}" = "$f" ] && out[$i]=cadeau.txt; done
		(cd "${f%/*}" && command "$prog" "${out[@]}")
		return
	fi
	command "$prog" "${out[@]}"
}
for __p in less more vim vi view nano head tail bat batcat nl; do
	eval "$__p() { __cadeau_open $__p \"\$@\"; }"
done
unset __p

# Tab completion: the gift is offered with the real files.
__cadeau_complete() {
	local cur=${COMP_WORDS[COMP_CWORD]} gift
	COMPREPLY=()
	case $cur in -*) return ;; esac
	mapfile -t COMPREPLY < <(compgen -f -- "$cur")
	gift=cadeau.txt
	[[ $cur == */* ]] && gift=${cur%/*}/cadeau.txt
	[[ $gift == "$cur"* ]] && [ ! -e "$gift" ] && COMPREPLY+=("$gift")
}
complete -o filenames -o bashdefault -F __cadeau_complete cat less more vim vi view nano head tail bat batcat nl
